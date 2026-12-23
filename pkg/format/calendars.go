package format

const (
	hijriEpochJDN      = 1948440 // 1 Muharram 1 AH (civil epoch)
	hijriCycleDays     = 10631   // 30-year cycle in the arithmetic calendar
	thaiBuddhistOffset = 543
	taiwanYearOffset   = 1911
	koreanYearOffset   = 2333
	hebrewEpochJDN     = 347998 // 1 Tishri 1 AM
)

// gregorianToJDN converts a proleptic Gregorian date to its integer Julian day
// number (Fliegel-Van Flandern formula).
func gregorianToJDN(y, m, d int) int {
	a := (14 - m) / 12
	yy := y + 4800 - a
	mm := m + 12*a - 3
	return d + (153*mm+2)/5 + 365*yy + yy/4 - yy/100 + yy/400 - 32045
}

func hijriLeap(year int) bool {
	return (11*(year%30)+14)%30 < 11
}

// gregorianToHijri converts a Gregorian calendar date to the arithmetic
// (civil/tabular) Islamic calendar used for Hijri formatting.
func gregorianToHijri(y, m, d int) (int, int, int) {
	days := gregorianToJDN(y, m, d) - hijriEpochJDN
	if days < 0 {
		return 0, 0, 0
	}
	cycles := days / hijriCycleDays
	rem := days % hijriCycleDays
	year := cycles*30 + 1
	for {
		yl := 354
		if hijriLeap(year) {
			yl = 355
		}
		if rem < yl {
			break
		}
		rem -= yl
		year++
	}
	month := 1
	for {
		ml := 29
		if month%2 == 1 {
			ml = 30
		}
		if month == 12 && hijriLeap(year) {
			ml = 30
		}
		if rem < ml {
			break
		}
		rem -= ml
		month++
	}
	return year, month, rem + 1
}

func hebrewLeap(year int) bool {
	return (7*year+1)%19 < 7
}

// hebrewElapsedDays returns the number of days from the Hebrew epoch to 1
// Tishri of year, including the postponement rules of the arithmetic calendar.
func hebrewElapsedDays(year int) int64 {
	months := (235*year - 234) / 19
	parts := 12084 + 13753*months
	day := 29*months + parts/25920
	if (3*(day+1))%7 < 3 {
		day++
	}
	return int64(day)
}

// gregorianToHebrew converts a Gregorian calendar date to the arithmetic
// Hebrew calendar (months numbered from Tishri = 1; leap years have 13 months
// with Adar I/Adar II as months 6 and 7).
func gregorianToHebrew(y, m, d int) (int, int, int) {
	dayOffset := int64(gregorianToJDN(y, m, d)) - hebrewEpochJDN
	year := int(float64(dayOffset)/365.2468) + 1
	if year < 1 {
		year = 1
	}
	for hebrewElapsedDays(year) > dayOffset {
		year--
	}
	for hebrewElapsedDays(year+1) <= dayOffset {
		year++
	}
	start := hebrewElapsedDays(year)
	dayOfYear := int(dayOffset - start)
	leap := hebrewLeap(year)
	yearLen := int(hebrewElapsedDays(year+1) - start)
	heshvan := 29
	if yearLen%10 == 5 {
		heshvan = 30
	}
	kislev := 30
	if yearLen%10 == 3 {
		kislev = 29
	}
	var monthLens []int
	if leap {
		monthLens = []int{30, heshvan, kislev, 29, 30, 30, 29, 30, 29, 30, 29, 30, 29}
	} else {
		monthLens = []int{30, heshvan, kislev, 29, 30, 29, 30, 29, 30, 29, 30, 29}
	}
	month := 1
	for _, l := range monthLens {
		if dayOfYear < l {
			break
		}
		dayOfYear -= l
		month++
	}
	return year, month, dayOfYear + 1
}

var hebrewMonthNames = [13]string{
	"תשרי", "חשוון", "כסלו", "טבת", "שבט", "אדר א׳", "אדר ב׳",
	"ניסן", "אייר", "סיון", "תמוז", "אב", "אלול",
}

var hebrewMonthNamesCommon = [12]string{
	"תשרי", "חשוון", "כסלו", "טבת", "שבט", "אדר", "ניסן", "אייר", "סיון", "תמוז", "אב", "אלול",
}

func hebrewMonthName(month, year int) string {
	if hebrewLeap(year) {
		if month >= 1 && month <= 13 {
			return hebrewMonthNames[month-1]
		}
		return ""
	}
	if month >= 1 && month <= 12 {
		return hebrewMonthNamesCommon[month-1]
	}
	return ""
}

var arabicHijriMonths = [12]string{
	"محرم", "صفر", "ربيع الأول", "ربيع الآخر", "جمادى الأولى", "جمادى الآخرة",
	"رجب", "شعبان", "رمضان", "شوال", "ذو القعدة", "ذو الحجة",
}
