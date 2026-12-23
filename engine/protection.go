package engine

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash"
	"strconv"
	"strings"
	"unicode/utf16"
)

// SheetProtectionOptions mirrors the OOXML <sheetProtection> permission
// attributes. Each bool uses OOXML's raw protected/prohibited semantics: true
// blocks the operation and false permits it.
type SheetProtectionOptions struct {
	Objects             bool
	Scenarios           bool
	FormatCells         bool
	FormatColumns       bool
	FormatRows          bool
	InsertColumns       bool
	InsertRows          bool
	InsertHyperlinks    bool
	DeleteColumns       bool
	DeleteRows          bool
	SelectLockedCells   bool
	SelectUnlockedCells bool
	Sort                bool
	AutoFilter          bool
	PivotTables         bool
}

// DefaultSheetProtectionOptions returns Excel's OOXML defaults for a protected
// sheet: most edit operations are prohibited, while selecting cells and
// object/scenario edits are permitted unless explicitly blocked.
func DefaultSheetProtectionOptions() SheetProtectionOptions {
	return SheetProtectionOptions{
		FormatCells:      true,
		FormatColumns:    true,
		FormatRows:       true,
		InsertColumns:    true,
		InsertRows:       true,
		InsertHyperlinks: true,
		DeleteColumns:    true,
		DeleteRows:       true,
		Sort:             true,
		AutoFilter:       true,
		PivotTables:      true,
	}
}

type sheetPermission uint8

const (
	permFormatCells sheetPermission = iota
	permFormatColumns
	permFormatRows
	permInsertColumns
	permInsertRows
	permInsertHyperlinks
	permDeleteColumns
	permDeleteRows
	permSort
	permAutoFilter
	permPivotTables
	permObjects
	permScenarios
)

// sheetPermissionProhibited reports whether opts prohibit an operation. OOXML
// true means prohibited and false permits the operation.
func sheetPermissionProhibited(opts *SheetProtectionOptions, perm sheetPermission) bool {
	if opts == nil {
		return true
	}
	switch perm {
	case permFormatCells:
		return opts.FormatCells
	case permFormatColumns:
		return opts.FormatColumns
	case permFormatRows:
		return opts.FormatRows
	case permInsertColumns:
		return opts.InsertColumns
	case permInsertRows:
		return opts.InsertRows
	case permInsertHyperlinks:
		return opts.InsertHyperlinks
	case permDeleteColumns:
		return opts.DeleteColumns
	case permDeleteRows:
		return opts.DeleteRows
	case permSort:
		return opts.Sort
	case permAutoFilter:
		return opts.AutoFilter
	case permPivotTables:
		return opts.PivotTables
	case permObjects:
		return opts.Objects
	case permScenarios:
		return opts.Scenarios
	default:
		return true
	}
}

// checkSheetPermissionLocked validates the sheet exists and that a protected
// sheet's protection options permit the requested operation. When a sheet is
// protected without modeled protection options, legacy coarse protection
// rejects the operation.
func (wb *Workbook) checkSheetPermissionLocked(sheet uint16, perm sheetPermission) error {
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	meta := wb.sheetMeta[sheet]
	if !meta.Protected {
		return nil
	}
	if sheetPermissionProhibited(meta.ProtectionOptions, perm) {
		return ErrSheetProtected
	}
	return nil
}

// PasswordHash mirrors the OOXML protection password hash attributes. Either
// the legacy 16-bit hex Password attribute or the modern algorithm/salt/spin
// hash fields are populated.
type PasswordHash struct {
	Password      string // legacy hex hash (OOXML password / workbookPassword)
	AlgorithmName string // modern hash algorithm, e.g. "SHA-512"
	HashValue     string // base64 digest
	SaltValue     string // base64 salt
	SpinCount     uint32
}

// IsZero reports whether no password hash is stored.
func (h PasswordHash) IsZero() bool {
	return strings.TrimSpace(h.Password) == "" &&
		strings.TrimSpace(h.AlgorithmName) == "" &&
		strings.TrimSpace(h.HashValue) == "" &&
		strings.TrimSpace(h.SaltValue) == "" &&
		h.SpinCount == 0
}

// LegacyPasswordHash returns a PasswordHash using OOXML's legacy 16-bit
// password hash algorithm.
func LegacyPasswordHash(password string) PasswordHash {
	if password == "" {
		return PasswordHash{}
	}
	return PasswordHash{Password: fmt.Sprintf("%04X", legacyPasswordBits(password))}
}

// legacyPasswordBits implements the legacy Excel/OOXML 16-bit password hash.
func legacyPasswordBits(password string) uint16 {
	var hash uint16
	idx := 1
	for _, r := range password {
		value := uint64(r) << uint(idx)
		rotated := value >> 15
		value &= 0x7fff
		hash ^= uint16(value | rotated)
		idx++
	}
	hash ^= uint16(idx - 1)
	hash ^= 0xCE4B
	return hash
}

// Verify reports whether password matches the stored legacy or modern hash.
func (h PasswordHash) Verify(password string) bool {
	if strings.TrimSpace(h.HashValue) != "" && strings.TrimSpace(h.AlgorithmName) != "" &&
		strings.TrimSpace(h.SaltValue) != "" {
		newHash := passwordHasher(h.AlgorithmName)
		if newHash == nil {
			return false
		}
		salt, err := base64.StdEncoding.DecodeString(strings.TrimSpace(h.SaltValue))
		if err != nil {
			return false
		}
		want, err := base64.StdEncoding.DecodeString(strings.TrimSpace(h.HashValue))
		if err != nil {
			return false
		}
		u16 := utf16.Encode([]rune(password))
		pw := make([]byte, len(u16)*2)
		for i, v := range u16 {
			binary.LittleEndian.PutUint16(pw[i*2:], v)
		}
		hasher := newHash()
		hasher.Write(salt)
		hasher.Write(pw)
		result := hasher.Sum(nil)
		var counter [4]byte
		for i := uint32(0); i < h.SpinCount; i++ {
			binary.LittleEndian.PutUint32(counter[:], i)
			hasher = newHash()
			hasher.Write(result)
			hasher.Write(counter[:])
			result = hasher.Sum(nil)
		}
		return subtle.ConstantTimeCompare(result, want) == 1
	}
	if strings.TrimSpace(h.Password) != "" {
		want, err := strconv.ParseUint(strings.TrimSpace(h.Password), 16, 16)
		if err != nil {
			return false
		}
		return uint16(want) == legacyPasswordBits(password)
	}
	return false
}

func passwordHasher(name string) func() hash.Hash {
	norm := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(name), "-", ""))
	switch norm {
	case "MD5":
		return md5.New
	case "SHA1":
		return sha1.New
	case "SHA256":
		return sha256.New
	case "SHA384":
		return sha512.New384
	case "SHA512":
		return sha512.New
	default:
		return nil
	}
}

// SetSheetProtectionPassword stores a legacy password hash for the sheet. An
// empty password clears the stored hash.
func (wb *Workbook) SetSheetProtectionPassword(sheet uint16, password string) error {
	return wb.SetSheetProtectionHash(sheet, LegacyPasswordHash(password))
}

// SetSheetProtectionOptions replaces a sheet's per-permission protection
// options. A nil opts clears the modeled options (keeping the legacy
// coarse-grained protection behavior).
func (wb *Workbook) SetSheetProtectionOptions(sheet uint16, opts *SheetProtectionOptions) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	pre := wb.beginFullEditLocked()
	meta := wb.sheetMeta[sheet].clone()
	if opts == nil {
		meta.ProtectionOptions = nil
	} else {
		cp := *opts
		meta.ProtectionOptions = &cp
	}
	wb.sheetMeta[sheet] = meta
	wb.publishLocked()
	wb.commitFullEditLocked("SetSheetProtectionOptions", pre)
	return nil
}

// SheetProtectionOptions returns a copy of a sheet's protection options, or
// nil when options are not modeled.
func (wb *Workbook) SheetProtectionOptions(sheet uint16) *SheetProtectionOptions {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return nil
	}
	return cloneSheetProtectionOptions(wb.sheetMeta[sheet].ProtectionOptions)
}

func cloneSheetProtectionOptions(o *SheetProtectionOptions) *SheetProtectionOptions {
	if o == nil {
		return nil
	}
	cp := *o
	return &cp
}

// SheetProtectionOptions returns a copy of a sheet's protection options from
// the snapshot, or nil when options are not modeled.
func (s *Snapshot) SheetProtectionOptions(sheet uint16) *SheetProtectionOptions {
	return cloneSheetProtectionOptions(s.SheetMeta[sheet].ProtectionOptions)
}

// SetWorkbookProtectionOptions updates workbook structure/windows/revision
// protection locks in one undoable edit.
func (wb *Workbook) SetWorkbookProtectionOptions(lockStructure, lockWindows, lockRevision bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	pre := wb.beginFullEditLocked()
	wb.structureProtected = lockStructure
	wb.lockWindows = lockWindows
	wb.lockRevision = lockRevision
	wb.publishLocked()
	wb.commitFullEditLocked("SetWorkbookProtectionOptions", pre)
}

// WorkbookProtectionOptions reports workbook structure/windows/revision lock
// flags.
func (wb *Workbook) WorkbookProtectionOptions() (structure, windows, revision bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.structureProtected, wb.lockWindows, wb.lockRevision
}

// SetSheetProtectionHash replaces the sheet's protection password hash.
func (wb *Workbook) SetSheetProtectionHash(sheet uint16, hash PasswordHash) error {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return fmt.Errorf("engine: sheet %d does not exist", sheet)
	}
	pre := wb.beginFullEditLocked()
	meta := wb.sheetMeta[sheet].clone()
	meta.ProtectionHash = hash
	wb.sheetMeta[sheet] = meta
	wb.publishLocked()
	wb.commitFullEditLocked("SetSheetProtectionHash", pre)
	return nil
}

// SheetProtectionHash returns the sheet's stored protection password hash.
func (wb *Workbook) SheetProtectionHash(sheet uint16) PasswordHash {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if int(sheet) >= len(wb.sheets) {
		return PasswordHash{}
	}
	return wb.sheetMeta[sheet].ProtectionHash
}

// VerifySheetPassword reports whether password matches the sheet's stored
// protection password hash.
func (wb *Workbook) VerifySheetPassword(sheet uint16, password string) bool {
	return wb.SheetProtectionHash(sheet).Verify(password)
}

// SheetProtectionHash returns the sheet's stored protection password hash from
// the snapshot.
func (s *Snapshot) SheetProtectionHash(sheet uint16) PasswordHash {
	return s.SheetMeta[sheet].ProtectionHash
}

// SetWorkbookStructurePassword stores a legacy password hash for workbook
// structure protection. An empty password clears the stored hash.
func (wb *Workbook) SetWorkbookStructurePassword(password string) {
	wb.SetWorkbookStructureHash(LegacyPasswordHash(password))
}

// SetWorkbookStructureHash replaces the workbook structure protection hash.
func (wb *Workbook) SetWorkbookStructureHash(hash PasswordHash) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	pre := wb.beginFullEditLocked()
	wb.structureHash = hash
	wb.publishLocked()
	wb.commitFullEditLocked("SetWorkbookStructureHash", pre)
}

// WorkbookStructureHash returns the workbook structure protection hash.
func (wb *Workbook) WorkbookStructureHash() PasswordHash {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return wb.structureHash
}

// VerifyWorkbookStructurePassword reports whether password matches the workbook
// structure protection password hash.
func (wb *Workbook) VerifyWorkbookStructurePassword(password string) bool {
	return wb.WorkbookStructureHash().Verify(password)
}

// WorkbookStructureHash returns the workbook structure protection hash from
// the snapshot.
func (s *Snapshot) WorkbookStructureHash() PasswordHash {
	return s.StructureHash
}
