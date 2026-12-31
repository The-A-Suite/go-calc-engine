// Package formula implements Excel formula lexing, parsing, bytecode
// compilation, evaluation, reference rewriting, and the built-in function
// library.
package formula

import (
	"math"
	"strings"

	"github.com/The-A-Suite/go-calc-engine/cell"
)

// Builtin is a native function implementation. Exactly one of Fn (eager),
// RefFn (returns a reference) or LazyFn (thunk-based) is set.
type Builtin struct {
	Name    string
	MinArgs int
	MaxArgs int // -1 = variadic
	Lazy    bool
	// RefArg0 keeps a bare cell reference in argument 0 as a reference rather
	// than collapsing it to its value, so functions such as ROW can inspect
	// the coordinates.
	RefArg0 bool
	// RefArg1 keeps a bare cell reference in argument 1 as a reference (CELL).
	RefArg1 bool
	// ArrayAware functions consume array/reference arguments natively instead
	// of being scalar-lifted element-wise by the VM.
	ArrayAware bool
	// RefArgs keeps bare cell references in every argument as references so
	// aggregates can apply Excel's reference rules (text and logicals inside
	// references are ignored, while direct literal arguments are coerced).
	RefArgs bool
	// AcceptOmitted keeps TypeOmitted arguments intact (ISOMITTED, REDUCE,
	// SCAN) instead of normalizing them to Empty.
	AcceptOmitted bool
	Fn            func(*VM, []Value) cell.CellValue
	RefFn         func(*VM, []Value) Value
	LazyFn        func(*VM, []ArgThunk) (cell.CellValue, error)
}

var (
	funcTable []Builtin
	funcIndex map[string]uint16
)

func init() {
	// Aggregates.
	register("ABS", 1, 1, builtinAbs)
	register("AVERAGE", 1, -1, builtinAverage)
	register("COUNT", 1, -1, builtinCount)
	register("COUNTA", 1, -1, builtinCountA)
	register("COUNTBLANK", 1, 1, builtinCountBlank)
	register("COUNTIF", 2, 2, builtinCountIf)
	register("COUNTIFS", 2, -1, builtinCountIfs)
	register("SUMIF", 2, 3, builtinSumIf)
	register("SUMIFS", 3, -1, builtinSumIfs)
	register("AVERAGEIF", 2, 3, builtinAverageIf)
	register("AVERAGEIFS", 3, -1, builtinAverageIfs)
	register("MAX", 1, -1, builtinMax)
	register("MIN", 1, -1, builtinMin)
	register("SUM", 1, -1, builtinSum)
	register("PRODUCT", 0, -1, builtinProduct)
	register("SUMPRODUCT", 1, -1, builtinSumProduct)
	register("SUBTOTAL", 2, -1, builtinSubtotal)
	register("AGGREGATE", 3, -1, builtinAggregate)
	register("MMULT", 2, 2, builtinMMult)
	register("TRANSPOSE", 1, 1, builtinTranspose)
	register("MINIFS", 3, -1, builtinMinIfs)
	register("MAXIFS", 3, -1, builtinMaxIfs)
	register("MUNIT", 1, 1, builtinMunit)

	// Statistics.
	register("MEDIAN", 1, -1, builtinMedian)
	register("AVEDEV", 1, -1, builtinAveDev)
	register("DEVSQ", 1, -1, builtinDevSq)
	register("MODE.SNGL", 1, -1, builtinModeSingle)
	register("STDEV.S", 1, -1, builtinStdevS)
	register("STDEV.P", 1, -1, builtinStdevP)
	register("VAR.S", 1, -1, builtinVarS)
	register("VAR.P", 1, -1, builtinVarP)
	register("LARGE", 2, 2, builtinLarge)
	register("SMALL", 2, 2, builtinSmall)
	register("RANK.EQ", 2, 3, builtinRankEq)
	register("PERCENTILE.INC", 2, 2, builtinPercentileInc)
	register("QUARTILE.INC", 2, 2, builtinQuartileInc)
	register("MODE.MULT", 1, -1, builtinModeMult)
	register("RANK.AVG", 2, 3, builtinRankAvg)
	register("PERCENTILE.EXC", 2, 2, builtinPercentileExc)
	register("QUARTILE.EXC", 2, 2, builtinQuartileExc)
	register("CORREL", 2, 2, builtinCorrel)
	register("COVARIANCE.P", 2, 2, builtinCovarianceP)
	register("COVARIANCE.S", 2, 2, builtinCovarianceS)
	register("SLOPE", 2, 2, builtinSlope)
	register("INTERCEPT", 2, 2, builtinIntercept)
	register("RSQ", 2, 2, builtinRsq)
	register("FORECAST.LINEAR", 3, 3, builtinForecastLinear)
	register("PROB", 3, 4, builtinProb)
	register("PEARSON", 2, 2, builtinPearson)
	register("NORM.DIST", 4, 4, builtinNormDist)
	register("NORM.INV", 3, 3, builtinNormInv)
	register("NORM.S.DIST", 2, 2, builtinNormSDist)
	register("NORM.S.INV", 1, 1, builtinNormSInv)
	register("T.DIST", 3, 3, builtinTDist)
	register("T.INV", 2, 2, builtinTInv)
	register("CHISQ.DIST", 3, 3, builtinChiSqDist)
	register("F.DIST", 4, 4, builtinFDist)

	// Text.
	register("LEN", 1, 1, builtinLen)
	register("LEFT", 1, 2, builtinLeft)
	register("RIGHT", 1, 2, builtinRight)
	register("MID", 3, 3, builtinMid)
	register("FIND", 2, 3, builtinFind)
	register("SEARCH", 2, 3, builtinSearch)
	register("SUBSTITUTE", 3, 4, builtinSubstitute)
	register("PROPER", 1, 1, builtinProper)
	register("REPT", 2, 2, builtinRept)
	register("EXACT", 2, 2, builtinExact)
	register("CHAR", 1, 1, builtinChar)
	register("CODE", 1, 1, builtinCode)
	register("TRIM", 1, 1, builtinTrim)
	register("UPPER", 1, 1, builtinUpper)
	register("LOWER", 1, 1, builtinLower)
	register("CONCAT", 1, -1, builtinConcat)
	register("CONCATENATE", 1, -1, builtinConcat)
	register("REPLACE", 4, 4, builtinReplace)
	register("TEXT", 2, 2, builtinText)
	register("TEXTJOIN", 3, -1, builtinTextJoin)
	register("VALUE", 1, 1, builtinValue)
	register("NUMBERVALUE", 1, 3, builtinNumberValue)
	register("CLEAN", 1, 1, builtinClean)
	register("UNICHAR", 1, 1, builtinUnichar)
	register("UNICODE", 1, 1, builtinUnicode)
	register("TEXTSPLIT", 2, 6, builtinTextSplit)
	register("TEXTBEFORE", 2, 6, builtinTextBefore)
	register("TEXTAFTER", 2, 6, builtinTextAfter)
	register("VALUETOTEXT", 1, 2, builtinValueToText)
	register("ARRAYTOTEXT", 1, 2, builtinArrayToText)

	// Logical / information.
	register("AND", 1, -1, builtinAnd)
	register("OR", 1, -1, builtinOr)
	register("XOR", 1, -1, builtinXor)
	register("NOT", 1, 1, builtinNot)
	register("TRUE", 0, 0, builtinTrue)
	register("FALSE", 0, 0, builtinFalse)
	register("ISBLANK", 1, 1, builtinIsBlank)
	register("ISNUMBER", 1, 1, builtinIsNumber)
	register("ISTEXT", 1, 1, builtinIsText)
	register("ISLOGICAL", 1, 1, builtinIsLogical)
	register("ISERROR", 1, 1, builtinIsError)
	register("ISERR", 1, 1, builtinIsErr)
	register("ISNA", 1, 1, builtinIsNA)
	register("ISEVEN", 1, 1, builtinIsEven)
	register("ISODD", 1, 1, builtinIsOdd)
	register("ISNONTEXT", 1, 1, builtinIsNonText)
	register("T", 1, 1, builtinT)
	register("N", 1, 1, builtinN)
	register("NA", 0, 0, builtinNA)
	register("TYPE", 1, 1, builtinType)
	register("ERROR.TYPE", 1, 1, builtinErrorType)
	registerRef("ISREF", 1, 1, builtinIsRef)
	register("INFO", 1, 1, builtinInfo)

	// Math.
	register("ROUND", 2, 2, builtinRound)
	register("ROUNDUP", 2, 2, builtinRoundUp)
	register("ROUNDDOWN", 2, 2, builtinRoundDown)
	register("TRUNC", 1, 2, builtinTrunc)
	register("INT", 1, 1, builtinInt)
	register("MOD", 2, 2, builtinMod)
	register("POWER", 2, 2, builtinPower)
	register("SQRT", 1, 1, builtinSqrt)
	register("SIGN", 1, 1, builtinSign)
	register("EXP", 1, 1, builtinExp)
	register("LN", 1, 1, builtinLn)
	register("LOG", 1, 2, builtinLog)
	register("LOG10", 1, 1, builtinLog10)
	register("CEILING", 2, 2, builtinCeiling)
	register("CEILING.MATH", 1, 3, builtinCeilingMath)
	register("FLOOR", 2, 2, builtinFloor)
	register("FLOOR.MATH", 1, 3, builtinFloorMath)
	register("MROUND", 2, 2, builtinMRound)
	register("QUOTIENT", 2, 2, builtinQuotient)
	register("EVEN", 1, 1, builtinEven)
	register("ODD", 1, 1, builtinOdd)
	register("PI", 0, 0, builtinPi)
	register("RADIANS", 1, 1, builtinRadians)
	register("DEGREES", 1, 1, builtinDegrees)
	register("SIN", 1, 1, builtinSin)
	register("COS", 1, 1, builtinCos)
	register("TAN", 1, 1, builtinTan)
	register("ASIN", 1, 1, builtinAsin)
	register("ACOS", 1, 1, builtinAcos)
	register("ATAN", 1, 1, builtinAtan)
	register("ATAN2", 2, 2, builtinAtan2)
	register("SINH", 1, 1, builtinSinh)
	register("COSH", 1, 1, builtinCosh)
	register("TANH", 1, 1, builtinTanh)
	register("GCD", 1, -1, builtinGcd)
	register("LCM", 1, -1, builtinLcm)
	register("HYPOT", 1, -1, builtinHypot)
	register("FACT", 1, 1, builtinFact)
	register("FACTDOUBLE", 1, 1, builtinFactDouble)
	register("COMBIN", 2, 2, builtinCombin)
	register("PERMUT", 2, 2, builtinPermut)
	register("RAND", 0, 0, builtinRand)
	register("RANDBETWEEN", 2, 2, builtinRandBetween)
	register("SEQUENCE", 1, 4, builtinSequence)
	register("RANDARRAY", 0, 5, builtinRandArray)

	// Dynamic array shaping.
	register("FILTER", 2, 3, builtinFilter)
	register("SORT", 1, 4, builtinSort)
	register("SORTBY", 2, -1, builtinSortBy)
	register("UNIQUE", 1, 3, builtinUnique)
	register("HSTACK", 1, -1, builtinHStack)
	register("VSTACK", 1, -1, builtinVStack)
	register("TOCOL", 1, 3, builtinToCol)
	register("TOROW", 1, 3, builtinToRow)
	register("WRAPCOLS", 2, 3, builtinWrapCols)
	register("WRAPROWS", 2, 3, builtinWrapRows)
	register("TAKE", 2, 3, builtinTake)
	register("DROP", 2, 3, builtinDrop)
	register("EXPAND", 2, 4, builtinExpand)
	register("CHOOSECOLS", 2, -1, builtinChooseCols)
	register("CHOOSEROWS", 2, -1, builtinChooseRows)

	// Google Sheets compatibility.
	register("REGEXMATCH", 2, 2, builtinRegexMatch)
	register("REGEXEXTRACT", 2, 2, builtinRegexExtract)
	register("REGEXREPLACE", 3, 3, builtinRegexReplace)
	register("ARRAYFORMULA", 1, 1, builtinArrayFormula)
	register("ARRAY_CONSTRAIN", 3, 3, builtinArrayConstrain)
	register("FLATTEN", 1, -1, builtinFlatten)
	register("SPLIT", 2, 4, builtinSplit)
	register("JOIN", 2, -1, builtinJoin)
	register("SORTN", 1, -1, builtinSortN)
	register("COUNTUNIQUE", 1, -1, builtinCountUnique)
	register("COUNTUNIQUEIFS", 3, -1, builtinCountUniqueIfs)
	register("AVERAGE.WEIGHTED", 2, -1, builtinAverageWeighted)
	register("TO_TEXT", 1, 1, builtinToText)
	register("TO_PURE_NUMBER", 1, 1, builtinToPureNumber)
	register("TO_PERCENT", 1, 1, builtinToPercent)
	register("TO_DOLLARS", 1, 1, builtinToDollars)
	register("TO_DATE", 1, 1, builtinToDate)
	register("ISEMAIL", 1, 1, builtinIsEmail)
	register("ISURL", 1, 1, builtinIsURL)
	register("QUERY", 2, 3, builtinQuery)
	register("IMPORTDATA", 1, 1, builtinImportData)
	register("IMPORTHTML", 3, 3, builtinImportHTML)
	register("IMPORTXML", 2, 2, builtinImportXML)
	register("IMPORTFEED", 1, 3, builtinImportFeed)
	register("IMPORTRANGE", 2, 2, builtinImportRange)
	register("GOOGLEFINANCE", 1, 5, builtinGoogleFinance)
	register("GOOGLETRANSLATE", 1, 3, builtinGoogleTranslate)
	register("DETECTLANGUAGE", 1, 1, builtinDetectLanguage)
	register("IMAGE", 1, 5, builtinImage)
	register("SPARKLINE", 1, 2, builtinSparkline)

	// Relational/table join helpers.
	register("RELATED", 3, 3, builtinRelated)
	register("TABLEJOIN", 1, -1, builtinTableJoin)

	// Higher-order combinators and lambda helpers.
	registerAcceptOmitted("ISOMITTED", 1, 1, builtinIsOmitted)
	register("MAP", 2, -1, builtinMap)
	registerAcceptOmitted("REDUCE", 3, 3, builtinReduce)
	registerAcceptOmitted("SCAN", 3, 3, builtinScan)
	register("BYROW", 2, 2, builtinByRow)
	register("BYCOL", 2, 2, builtinByCol)
	register("MAKEARRAY", 3, 3, builtinMakeArray)

	// Date & time.
	register("DATE", 3, 3, builtinDate)
	register("YEAR", 1, 1, builtinYear)
	register("MONTH", 1, 1, builtinMonth)
	register("DAY", 1, 1, builtinDay)
	register("WEEKDAY", 1, 2, builtinWeekday)
	register("EDATE", 2, 2, builtinEdate)
	register("EOMONTH", 2, 2, builtinEomonth)
	register("DAYS", 2, 2, builtinDays)
	register("NETWORKDAYS", 2, 3, builtinNetworkDays)
	register("WORKDAY", 2, 3, builtinWorkday)
	register("TIME", 3, 3, builtinTime)
	register("HOUR", 1, 1, builtinHour)
	register("MINUTE", 1, 1, builtinMinute)
	register("SECOND", 1, 1, builtinSecond)
	register("TODAY", 0, 0, builtinToday)
	register("NOW", 0, 0, builtinNow)
	register("DATEDIF", 3, 3, builtinDatedif)
	register("DAYS360", 2, 3, builtinDays360)
	register("WEEKNUM", 1, 2, builtinWeeknum)
	register("ISOWEEKNUM", 1, 1, builtinIsoWeeknum)
	register("DATEVALUE", 1, 1, builtinDateValue)
	register("TIMEVALUE", 1, 1, builtinTimeValue)
	register("YEARFRAC", 2, 3, builtinYearFrac)
	register("NETWORKDAYS.INTL", 2, 4, builtinNetworkDaysIntl)
	register("WORKDAY.INTL", 2, 4, builtinWorkdayIntl)

	// Lookup.
	register("LOOKUP", 2, 3, builtinLookup)
	register("MATCH", 2, 3, builtinMatch)
	register("VLOOKUP", 3, 4, builtinVLookup)
	register("HLOOKUP", 3, 4, builtinHLookup)
	register("XLOOKUP", 3, 6, builtinXLookup)
	register("XMATCH", 2, 4, builtinXMatch)
	registerRefFn("INDEX", 2, 4, false, builtinIndex)
	register("CELL", 1, 2, builtinCell)
	funcTable[len(funcTable)-1].RefArg1 = true
	register("GETPIVOTDATA", 2, -1, builtinGetPivotData)
	funcTable[len(funcTable)-1].RefArg1 = true
	registerRef("SHEET", 0, 1, builtinSheet)
	registerRef("SHEETS", 0, 1, builtinSheets)
	registerRef("FORMULATEXT", 1, 1, builtinFormulaText)
	registerRef("ISFORMULA", 1, 1, builtinIsFormula)

	// Reference.
	register("ROWS", 1, 1, builtinRows)
	register("COLUMNS", 1, 1, builtinColumns)
	registerRef("ROW", 0, 1, builtinRow)
	registerRef("COLUMN", 0, 1, builtinColumn)
	registerRefFn("OFFSET", 3, 5, true, builtinOffset)
	registerRefFn("INDIRECT", 1, 2, false, builtinIndirect)
	register("ADDRESS", 2, 5, builtinAddress)
	registerRef("AREAS", 1, 1, builtinAreas)
	registerRef("SINGLE", 1, 1, builtinSingle)
	register("HYPERLINK", 1, 2, builtinHyperlink)

	// Financial.
	register("PMT", 3, 5, builtinPmt)
	register("FV", 3, 5, builtinFv)
	register("PV", 3, 5, builtinPv)
	register("NPER", 3, 5, builtinNper)
	register("RATE", 3, 6, builtinRate)
	register("NPV", 2, -1, builtinNpv)
	register("IRR", 1, 2, builtinIrr)
	register("IPMT", 4, 6, builtinIpmt)
	register("PPMT", 4, 6, builtinPpmt)
	register("SLN", 3, 3, builtinSln)
	register("SYD", 4, 4, builtinSyd)
	register("DB", 4, 5, builtinDB)
	register("DDB", 4, 5, builtinDDB)
	register("VDB", 5, 7, builtinVdb)
	register("EFFECT", 2, 2, builtinEffect)
	register("NOMINAL", 2, 2, builtinNominal)
	register("MIRR", 3, 3, builtinMirr)
	register("XNPV", 3, 3, builtinXnpv)
	register("XIRR", 2, 3, builtinXirr)
	register("DOLLARDE", 2, 2, builtinDollarDe)
	register("DOLLARFR", 2, 2, builtinDollarFr)
	register("DISC", 4, 5, builtinDisc)
	register("PRICEDISC", 4, 5, builtinPriceDisc)
	register("YIELDDISC", 4, 5, builtinYieldDisc)
	register("INTRATE", 4, 5, builtinIntRate)
	register("RECEIVED", 4, 5, builtinReceived)

	// Database.
	register("DSUM", 3, 3, builtinDSum)
	register("DAVERAGE", 3, 3, builtinDAverage)
	register("DCOUNT", 3, 3, builtinDCount)
	register("DCOUNTA", 3, 3, builtinDCountA)
	register("DGET", 3, 3, builtinDGet)
	register("DMAX", 3, 3, builtinDMax)
	register("DMIN", 3, 3, builtinDMin)
	register("DPRODUCT", 3, 3, builtinDProduct)
	register("DSTDEV", 3, 3, builtinDStdev)
	register("DSTDEVP", 3, 3, builtinDStdevp)
	register("DVAR", 3, 3, builtinDVar)
	register("DVARP", 3, 3, builtinDVarP)

	// Modern aggregation, text/number conversion, and regex helpers.
	register("PERCENTOF", 2, 2, builtinPercentOf)
	register("REGEXTEST", 2, 3, builtinRegexTest)
	register("GROUPBY", 3, 4, builtinGroupBy)
	register("PIVOTBY", 4, 5, builtinPivotBy)
	register("ROMAN", 1, 2, builtinRoman)
	register("ARABIC", 1, 1, builtinArabic)
	register("BASE", 2, 3, builtinBase)
	register("DECIMAL", 2, 2, builtinDecimal)
	register("FIXED", 1, 3, builtinFixed)
	register("DOLLAR", 1, 2, builtinDollar)

	// Engineering: bitwise, base conversion, complex, special functions.
	register("BITAND", 2, 2, builtinBitAnd)
	register("BITOR", 2, 2, builtinBitOr)
	register("BITXOR", 2, 2, builtinBitXor)
	register("BITLSHIFT", 2, 2, builtinBitLShift)
	register("BITRSHIFT", 2, 2, builtinBitRShift)
	register("BIN2DEC", 1, 1, builtinBin2Dec)
	register("BIN2HEX", 1, 2, builtinBin2Hex)
	register("BIN2OCT", 1, 2, builtinBin2Oct)
	register("DEC2BIN", 1, 2, builtinDec2Bin)
	register("DEC2HEX", 1, 2, builtinDec2Hex)
	register("DEC2OCT", 1, 2, builtinDec2Oct)
	register("HEX2BIN", 1, 2, builtinHex2Bin)
	register("HEX2DEC", 1, 1, builtinHex2Dec)
	register("HEX2OCT", 1, 2, builtinHex2Oct)
	register("OCT2BIN", 1, 2, builtinOct2Bin)
	register("OCT2DEC", 1, 1, builtinOct2Dec)
	register("OCT2HEX", 1, 2, builtinOct2Hex)
	register("COMPLEX", 2, 3, builtinComplex)
	register("IMABS", 1, 1, builtinImAbs)
	register("IMAGINARY", 1, 1, builtinImaginary)
	register("IMREAL", 1, 1, builtinImReal)
	register("IMARGUMENT", 1, 1, builtinImArgument)
	register("IMCONJUGATE", 1, 1, builtinImConjugate)
	register("IMDIV", 2, 2, builtinImDiv)
	register("IMPRODUCT", 1, -1, builtinImProduct)
	register("IMSUM", 1, -1, builtinImSum)
	register("IMSUB", 2, 2, builtinImSub)
	register("IMEXP", 1, 1, builtinImExp)
	register("IMLN", 1, 1, builtinImLn)
	register("IMLOG10", 1, 1, builtinImLog10)
	register("IMLOG2", 1, 1, builtinImLog2)
	register("IMPOWER", 2, 2, builtinImPower)
	register("IMSQRT", 1, 1, builtinImSqrt)
	register("IMCOS", 1, 1, builtinImCos)
	register("IMCOSH", 1, 1, builtinImCosh)
	register("IMSIN", 1, 1, builtinImSin)
	register("IMSINH", 1, 1, builtinImSinh)
	register("IMTAN", 1, 1, builtinImTan)
	register("IMTANH", 1, 1, builtinImTanh)
	register("IMCOT", 1, 1, builtinImCot)
	register("IMSEC", 1, 1, builtinImSec)
	register("IMCSC", 1, 1, builtinImCsc)
	register("IMSECH", 1, 1, builtinImSech)
	register("IMCSCH", 1, 1, builtinImCsch)
	register("BESSELI", 2, 2, builtinBesselI)
	register("BESSELJ", 2, 2, builtinBesselJ)
	register("BESSELK", 2, 2, builtinBesselK)
	register("BESSELY", 2, 2, builtinBesselY)
	register("ERF", 1, 2, builtinErf)
	register("ERF.PRECISE", 1, 1, builtinErfPrecise)
	register("ERFC", 1, 1, builtinErfc)
	register("ERFC.PRECISE", 1, 1, builtinErfc)
	register("DELTA", 1, 2, builtinDelta)
	register("GESTEP", 1, 2, builtinGeStep)
	register("CONVERT", 3, 3, builtinConvert)

	// Additional math, trig, and matrix functions.
	register("SUMSQ", 1, -1, builtinSumSq)
	register("SUMX2MY2", 2, 2, builtinSumX2MY2)
	register("SUMX2PY2", 2, 2, builtinSumX2PY2)
	register("SUMXMY2", 2, 2, builtinSumXMY2)
	register("SERIESSUM", 4, 4, builtinSeriesSum)
	register("SQRTPI", 1, 1, builtinSqrtPi)
	register("MULTINOMIAL", 1, -1, builtinMultinomial)
	register("COMBINA", 2, 2, builtinCombina)
	register("PERMUTATIONA", 2, 2, builtinPermutationA)
	register("ISO.CEILING", 1, 2, builtinIsoCeiling)
	register("CEILING.PRECISE", 1, 2, builtinIsoCeiling)
	register("FLOOR.PRECISE", 1, 2, builtinFloorPrecise)
	register("ASINH", 1, 1, builtinAsinh)
	register("ACOSH", 1, 1, builtinAcosh)
	register("ATANH", 1, 1, builtinAtanh)
	register("ACOT", 1, 1, builtinAcot)
	register("ACOTH", 1, 1, builtinAcoth)
	register("ASEC", 1, 1, builtinAsec)
	register("ASECH", 1, 1, builtinAsech)
	register("COT", 1, 1, builtinCot)
	register("COTH", 1, 1, builtinCoth)
	register("SEC", 1, 1, builtinSec)
	register("SECH", 1, 1, builtinSech)
	register("CSC", 1, 1, builtinCsc)
	register("CSCH", 1, 1, builtinCsch)
	register("MDETERM", 1, 1, builtinMDeterm)
	register("MINVERSE", 1, 1, builtinMInverse)

	// Statistical distributions, tests, regression, and descriptive breadth.
	register("BETA.DIST", 4, 6, builtinBetaDist)
	register("BETA.INV", 3, 5, builtinBetaInv)
	register("BINOM.DIST", 4, 4, builtinBinomDist)
	register("BINOM.DIST.RANGE", 3, 4, builtinBinomDistRange)
	register("BINOM.INV", 3, 3, builtinBinomInv)
	register("CHISQ.DIST.RT", 2, 2, builtinChiSqDistRT)
	register("CHISQ.INV", 2, 2, builtinChiSqInv)
	register("CHISQ.INV.RT", 2, 2, builtinChiSqInvRT)
	register("CHISQ.TEST", 2, 2, builtinChiSqTest)
	register("CONFIDENCE.NORM", 3, 3, builtinConfidenceNorm)
	register("CONFIDENCE.T", 3, 3, builtinConfidenceT)
	register("EXPON.DIST", 3, 3, builtinExponDist)
	register("F.DIST.RT", 3, 3, builtinFDistRT)
	register("F.INV", 3, 3, builtinFInv)
	register("F.INV.RT", 3, 3, builtinFInvRT)
	register("F.TEST", 2, 2, builtinFTest)
	register("GAMMA", 1, 1, builtinGamma)
	register("GAMMALN", 1, 1, builtinGammaLn)
	register("GAMMALN.PRECISE", 1, 1, builtinGammaLn)
	register("GAMMA.DIST", 4, 4, builtinGammaDist)
	register("GAMMA.INV", 3, 3, builtinGammaInv)
	register("HYPGEOM.DIST", 5, 5, builtinHypGeomDist)
	register("LOGNORM.DIST", 4, 4, builtinLogNormDist)
	register("LOGNORM.INV", 3, 3, builtinLogNormInv)
	register("NEGBINOM.DIST", 4, 4, builtinNegBinomDist)
	register("POISSON.DIST", 3, 3, builtinPoissonDist)
	register("T.DIST.RT", 2, 2, builtinTDistRT)
	register("T.DIST.2T", 2, 2, builtinTDist2T)
	register("T.INV.2T", 2, 2, builtinTInv2T)
	register("T.TEST", 4, 4, builtinTTest)
	register("WEIBULL.DIST", 4, 4, builtinWeibullDist)
	register("Z.TEST", 2, 3, builtinZTest)
	register("FISHER", 1, 1, builtinFisher)
	register("FISHERINV", 1, 1, builtinFisherInv)
	register("FORECAST.ETS", 3, 6, builtinForecastETS)
	register("FORECAST.ETS.CONFINT", 3, 7, builtinForecastETSConfint)
	register("FORECAST.ETS.SEASONALITY", 2, 4, builtinForecastETSSeasonality)
	register("FORECAST.ETS.STAT", 3, 6, builtinForecastETSStat)
	register("GEOMEAN", 1, -1, builtinGeoMean)
	register("HARMEAN", 1, -1, builtinHarMean)
	register("TRIMMEAN", 2, 2, builtinTrimMean)
	register("SKEW", 1, -1, builtinSkew)
	register("SKEW.P", 1, -1, builtinSkewP)
	register("KURT", 1, -1, builtinKurt)
	register("STANDARDIZE", 3, 3, builtinStandardize)
	register("PERCENTRANK.INC", 2, 3, builtinPercentRankInc)
	register("PERCENTRANK.EXC", 2, 3, builtinPercentRankExc)
	register("FREQUENCY", 2, 2, builtinFrequency)
	register("LINEST", 1, 4, builtinLinest)
	register("LOGEST", 1, 4, builtinLogest)
	register("TREND", 1, 4, builtinTrend)
	register("GROWTH", 1, 4, builtinGrowth)
	register("STEYX", 2, 2, builtinSteyx)

	// Pre-2010 statistical aliases and A-variants.
	register("STDEV", 1, -1, builtinLegacyStdev)
	register("STDEVP", 1, -1, builtinLegacyStdevp)
	register("VAR", 1, -1, builtinLegacyVar)
	register("VARP", 1, -1, builtinLegacyVarp)
	register("MODE", 1, -1, builtinLegacyMode)
	register("RANK", 2, 3, builtinRankEq)
	register("PERCENTILE", 2, 2, builtinLegacyPercentile)
	register("QUARTILE", 2, 2, builtinLegacyQuartile)
	register("PERCENTRANK", 2, 3, builtinPercentRankInc)
	register("COVAR", 2, 2, builtinLegacyCovar)
	register("FORECAST", 3, 3, builtinLegacyForecast)
	register("NORMDIST", 4, 4, builtinLegacyNormDist)
	register("NORMINV", 3, 3, builtinLegacyNormInv)
	register("NORMSDIST", 1, 1, builtinLegacyNormSDist)
	register("NORMSINV", 1, 1, builtinLegacyNormSInv)
	register("TDIST", 3, 3, builtinLegacyTDist)
	register("TINV", 2, 2, builtinLegacyTInv)
	register("FDIST", 3, 3, builtinLegacyFDist)
	register("FINV", 3, 3, builtinLegacyFInv)
	register("CHIDIST", 2, 2, builtinLegacyChiDist)
	register("CHIINV", 2, 2, builtinLegacyChiInv)
	register("BINOMDIST", 4, 4, builtinLegacyBinomDist)
	register("CRITBINOM", 3, 3, builtinLegacyCritBinom)
	register("POISSON", 3, 3, builtinLegacyPoisson)
	register("EXPONDIST", 3, 3, builtinLegacyExponDist)
	register("WEIBULL", 4, 4, builtinLegacyWeibull)
	register("LOGNORMDIST", 3, 3, builtinLegacyLogNormDist)
	register("LOGINV", 3, 3, builtinLegacyLogInv)
	register("GAMMADIST", 4, 4, builtinLegacyGammaDist)
	register("GAMMAINV", 3, 3, builtinLegacyGammaInv)
	register("HYPGEOMDIST", 4, 4, builtinLegacyHypGeomDist)
	register("NEGBINOMDIST", 3, 3, builtinLegacyNegBinomDist)
	register("BETADIST", 3, 5, builtinLegacyBetaDist)
	register("BETAINV", 3, 5, builtinLegacyBetaInv)
	register("CONFIDENCE", 3, 3, builtinLegacyConfidence)
	register("STDEVA", 1, -1, builtinStdevA)
	register("STDEVPA", 1, -1, builtinStdevPA)
	register("VARA", 1, -1, builtinVarA)
	register("VARPA", 1, -1, builtinVarPA)

	// Financial depth: bonds, coupons, odd periods, T-bills, loans.
	register("PRICE", 5, 7, builtinPrice)
	register("YIELD", 5, 7, builtinYield)
	register("PRICEMAT", 5, 6, builtinPriceMat)
	register("YIELDMAT", 5, 6, builtinYieldMat)
	register("DURATION", 5, 6, builtinDuration)
	register("MDURATION", 5, 6, builtinMDuration)
	register("COUPDAYS", 3, 4, builtinCoupDays)
	register("COUPDAYBS", 3, 4, builtinCoupDayBS)
	register("COUPDAYSNC", 3, 4, builtinCoupDaysNC)
	register("COUPNCD", 3, 4, builtinCoupNCD)
	register("COUPNUM", 3, 4, builtinCoupNum)
	register("COUPPCD", 3, 4, builtinCoupPCD)
	register("ACCRINT", 6, 8, builtinAccrint)
	register("ACCRINTM", 4, 5, builtinAccrintM)
	register("AMORDEGRC", 6, 7, builtinAmorDegrc)
	register("AMORLINC", 6, 7, builtinAmorLinc)
	register("ODDFPRICE", 8, 9, builtinOddFPrice)
	register("ODDFYIELD", 8, 9, builtinOddFYield)
	register("ODDLPRICE", 7, 8, builtinOddLPrice)
	register("ODDLYIELD", 7, 8, builtinOddLYield)
	register("TBILLEQ", 3, 3, builtinTBillEq)
	register("TBILLPRICE", 3, 3, builtinTBillPrice)
	register("TBILLYIELD", 3, 3, builtinTBillYield)
	register("CUMIPMT", 6, 6, builtinCumIPMT)
	register("CUMPRINC", 6, 6, builtinCumPrinc)
	register("ISPMT", 4, 4, builtinISPMT)
	register("PDURATION", 3, 3, builtinPDuration)
	register("RRI", 3, 3, builtinRRI)
	register("FVSCHEDULE", 2, 2, builtinFVSchedule)
	register("STOCKHISTORY", 1, -1, builtinStockHistory)

	// Text/web, modern reference/data helpers, and legacy automation stubs.
	register("WEBSERVICE", 1, 1, builtinWebService)
	register("FILTERXML", 2, 2, builtinFilterXML)
	register("ENCODEURL", 1, 1, builtinEncodeURL)
	register("BAHTTEXT", 1, 1, builtinBahtText)
	register("PHONETIC", 1, 1, builtinPhonetic)
	register("ASC", 1, 1, builtinASCText)
	register("DBCS", 1, 1, builtinDBCSText)
	register("JIS", 1, 1, builtinDBCSText)
	register("LEFTB", 1, 2, builtinLeftB)
	register("RIGHTB", 1, 2, builtinRightB)
	register("MIDB", 3, 3, builtinMidB)
	register("LENB", 1, 1, builtinLenB)
	register("REPLACEB", 4, 4, builtinReplaceB)
	register("FINDB", 2, 3, builtinFindB)
	register("SEARCHB", 2, 3, builtinSearchB)
	register("EPOCHTODATE", 1, 2, builtinEpochToDate)
	registerRef("ANCHORARRAY", 1, 1, builtinAnchorArray)
	registerRef("TRIMRANGE", 1, 3, builtinTrimRange)
	register("FIELDVALUE", 2, 2, builtinFieldValue)
	register("PY", 1, -1, builtinPY)
	register("RTD", 3, -1, builtinRTD)
	register("CALL", 1, -1, builtinCall)
	register("REGISTER.ID", 1, -1, builtinRegisterID)
	register("REGISTER", 1, -1, builtinRegister)
	register("CUBEKPIMEMBER", 3, 3, builtinCubeKPIMember)
	register("CUBEMEMBER", 2, 3, builtinCubeMember)
	register("CUBEMEMBERPROPERTY", 3, 3, builtinCubeMemberProperty)
	register("CUBERANKEDMEMBER", 3, 4, builtinCubeRankedMember)
	register("CUBESET", 2, 5, builtinCubeSet)
	register("CUBESETCOUNT", 1, 1, builtinCubeSetCount)
	register("CUBEVALUE", 1, -1, builtinCubeValue)
	register("EUROCONVERT", 3, 5, builtinEuroConvert)

	// Lazy (thunk-based).
	registerLazy("IF", 2, 3, builtinIF)
	registerLazy("IFS", 2, -1, builtinIFS)
	registerLazy("IFERROR", 2, 2, builtinIFError)
	registerLazy("IFNA", 2, 2, builtinIFNA)
	registerLazy("CHOOSE", 2, -1, builtinChoose)
	registerLazy("SWITCH", 3, -1, builtinSwitch)

	// Array-aware aggregates/logical reducers and reference/lookup functions
	// receive values and references directly rather than being lifted
	// element-wise.
	markArrayAware(
		"AVERAGE", "COUNT", "COUNTA", "COUNTIF", "COUNTIFS", "SUMIF", "SUMIFS",
		"AVERAGEIF", "AVERAGEIFS", "MAX", "MIN", "SUM", "PRODUCT", "SUMPRODUCT",
		"SUBTOTAL", "AGGREGATE", "COUNTBLANK", "MMULT", "TRANSPOSE",
		"MINIFS", "MAXIFS", "MUNIT",
		"MEDIAN", "AVEDEV", "DEVSQ", "MODE.SNGL", "MODE.MULT", "STDEV.S", "STDEV.P", "VAR.S",
		"VAR.P", "LARGE", "SMALL", "RANK.EQ", "RANK.AVG", "PERCENTILE.INC",
		"QUARTILE.INC", "PERCENTILE.EXC", "QUARTILE.EXC", "CORREL",
		"COVARIANCE.P", "COVARIANCE.S", "SLOPE", "INTERCEPT", "RSQ",
		"FORECAST.LINEAR", "PROB", "PEARSON",
		"HYPOT",
		"CONCAT", "CONCATENATE", "TEXTJOIN",
		"AND", "OR", "XOR", "TYPE",
		"GCD", "LCM",
		"MATCH", "LOOKUP", "VLOOKUP", "HLOOKUP", "XLOOKUP", "XMATCH", "INDEX",
		"CELL", "SHEET", "SHEETS", "FORMULATEXT", "ISFORMULA", "GETPIVOTDATA",
		"ISREF", "AREAS", "SINGLE",
		"ROWS", "COLUMNS", "ROW", "COLUMN",
		"NPV", "IRR", "MIRR", "XNPV", "XIRR",
		"SEQUENCE", "RANDARRAY",
		"FILTER", "SORT", "SORTBY", "UNIQUE", "HSTACK", "VSTACK",
		"TOCOL", "TOROW", "WRAPCOLS", "WRAPROWS", "TAKE", "DROP", "EXPAND",
		"CHOOSECOLS", "CHOOSEROWS",
		"ARRAYFORMULA", "ARRAY_CONSTRAIN", "FLATTEN", "SPLIT", "JOIN", "SORTN",
		"COUNTUNIQUE", "COUNTUNIQUEIFS", "AVERAGE.WEIGHTED",
		"QUERY",
		"IMPORTDATA", "IMPORTHTML", "IMPORTXML", "IMPORTFEED", "IMPORTRANGE",
		"GOOGLEFINANCE", "GOOGLETRANSLATE", "DETECTLANGUAGE",
		"IMAGE", "SPARKLINE",
		"RELATED", "TABLEJOIN",
		"TEXTSPLIT", "TEXTBEFORE", "TEXTAFTER", "VALUETOTEXT", "ARRAYTOTEXT",
		"ISOMITTED", "MAP", "REDUCE", "SCAN", "BYROW", "BYCOL", "MAKEARRAY",
		"DSUM", "DAVERAGE", "DCOUNT", "DCOUNTA", "DGET", "DMAX", "DMIN",
		"DPRODUCT", "DSTDEV", "DSTDEVP", "DVAR", "DVARP",
		"PERCENTOF", "GROUPBY", "PIVOTBY",
		"SUMSQ", "SUMX2MY2", "SUMX2PY2", "SUMXMY2", "SERIESSUM",
		"MULTINOMIAL", "MDETERM", "MINVERSE",
		"CHISQ.TEST", "F.TEST", "T.TEST", "Z.TEST",
		"FORECAST.ETS", "FORECAST.ETS.CONFINT", "FORECAST.ETS.SEASONALITY",
		"FORECAST.ETS.STAT",
		"GEOMEAN", "HARMEAN", "TRIMMEAN", "SKEW", "SKEW.P", "KURT",
		"PERCENTRANK.INC", "PERCENTRANK.EXC", "FREQUENCY",
		"LINEST", "LOGEST", "TREND", "GROWTH", "STEYX",
		"STDEV", "STDEVP", "VAR", "VARP", "MODE", "RANK", "PERCENTILE",
		"QUARTILE", "PERCENTRANK", "COVAR", "FORECAST",
		"STDEVA", "STDEVPA", "VARA", "VARPA",
		"FVSCHEDULE", "STOCKHISTORY",
		"ANCHORARRAY", "TRIMRANGE",
	)
	markRefArgs(
		"AVERAGE", "COUNT", "MAX", "MIN", "SUM", "PRODUCT", "MEDIAN",
		"AVEDEV", "DEVSQ", "MODE.SNGL", "MODE.MULT", "STDEV.S", "STDEV.P",
		"VAR.S", "VAR.P", "HYPOT", "SUMSQ", "SUMX2MY2", "SUMX2PY2", "SUMXMY2",
		"GEOMEAN", "HARMEAN", "TRIMMEAN", "SKEW", "SKEW.P", "KURT",
		"STDEV", "STDEVP", "VAR", "VARP", "MODE",
		"STDEVA", "STDEVPA", "VARA", "VARPA",
	)
	// Criteria functions keep bare cell references as references so a broken
	// external range (which compiles to a bare error value) is distinguishable
	// from a reference to a cell holding an error.
	markRefArgs(
		"SUMIF", "SUMIFS", "COUNTIF", "COUNTIFS", "AVERAGEIF", "AVERAGEIFS",
		"COUNTBLANK", "MINIFS", "MAXIFS",
	)
	// XLOOKUP distinguishes an omitted if_not_found/match_mode/search_mode
	// argument (,,) from a reference to a blank cell.
	if id, ok := funcIndex["XLOOKUP"]; ok {
		funcTable[id].AcceptOmitted = true
	}
}

func markRefArgs(names ...string) {
	for _, name := range names {
		if id, ok := funcIndex[name]; ok {
			funcTable[id].RefArgs = true
		}
	}
}

func markArrayAware(names ...string) {
	for _, name := range names {
		if id, ok := funcIndex[name]; ok {
			funcTable[id].ArrayAware = true
		}
	}
}

func register(name string, min, max int, fn func(*VM, []Value) cell.CellValue) {
	if funcIndex == nil {
		funcIndex = make(map[string]uint16)
	}
	funcIndex[name] = uint16(len(funcTable))
	funcTable = append(funcTable, Builtin{Name: name, MinArgs: min, MaxArgs: max, Fn: fn})
}

func registerAcceptOmitted(name string, min, max int, fn func(*VM, []Value) cell.CellValue) {
	register(name, min, max, fn)
	funcTable[len(funcTable)-1].AcceptOmitted = true
}

func registerLazy(name string, min, max int, fn func(*VM, []ArgThunk) (cell.CellValue, error)) {
	if funcIndex == nil {
		funcIndex = make(map[string]uint16)
	}
	funcIndex[name] = uint16(len(funcTable))
	funcTable = append(funcTable, Builtin{Name: name, MinArgs: min, MaxArgs: max, Lazy: true, LazyFn: fn})
}

// registerRef registers a function whose first argument must stay a reference.
func registerRef(name string, min, max int, fn func(*VM, []Value) cell.CellValue) {
	register(name, min, max, fn)
	funcTable[len(funcTable)-1].RefArg0 = true
}

// registerRefFn registers a function that returns a reference (OFFSET,
// INDIRECT). arg0Ref keeps argument 0 as a reference instead of a value.
func registerRefFn(name string, min, max int, arg0Ref bool, fn func(*VM, []Value) Value) {
	register(name, min, max, nil)
	funcTable[len(funcTable)-1].RefArg0 = arg0Ref
	funcTable[len(funcTable)-1].RefFn = fn
}

// LookupBuiltin resolves a function name (case-insensitive) to its registry id.
func LookupBuiltin(name string) (uint16, *Builtin, bool) {
	id, ok := funcIndex[strings.ToUpper(name)]
	if !ok {
		return 0, nil, false
	}
	return id, &funcTable[id], true
}

func builtinByID(id uint16) *Builtin {
	if int(id) >= len(funcTable) {
		return nil
	}
	return &funcTable[id]
}

type aggResult struct {
	nums   []float64
	errVal cell.CellValue
	hasErr bool
}

// collectNumbers gathers numeric operands. Inside references, text/bool/empty
// are ignored and errors propagate. Direct scalar arguments are coerced per
// the arithmetic rules (numeric text and booleans become numbers).
func (vm *VM) collectNumbers(args []Value) aggResult {
	var r aggResult
	for _, arg := range args {
		if r.hasErr {
			return r
		}
		if arg.Ref != nil || vm.isArrayValue(arg.Val) {
			vm.eachCell(arg, func(c cell.CellValue) {
				switch c.Type {
				case cell.TypeError:
					if !r.hasErr {
						r.errVal, r.hasErr = c, true
					}
				case cell.TypeNumber:
					r.nums = append(r.nums, c.Num)
				}
			})
			continue
		}

		switch arg.Val.Type {
		case cell.TypeError:
			r.errVal, r.hasErr = arg.Val, true
		case cell.TypeNumber:
			r.nums = append(r.nums, arg.Val.Num)
		case cell.TypeEmpty:
			// ignored
		case cell.TypeBool, cell.TypeString:
			f, ec := cell.ToNumber(arg.Val, vm.resolve)
			if ec != cell.ErrNone {
				r.errVal, r.hasErr = cell.NewError(ec), true
				return r
			}
			r.nums = append(r.nums, f)
		}
	}
	return r
}

func (vm *VM) rangeStatsArg(args []Value) (RangeStats, bool) {
	if len(args) != 1 || args[0].Ref == nil || len(args[0].Areas) > 0 {
		return RangeStats{}, false
	}
	rs, ok := vm.src.(RangeStatsSource)
	if !ok {
		return RangeStats{}, false
	}
	ref := args[0].Ref
	return rs.RangeStats(ref.Sheet, ref.R1, ref.C1, ref.R2, ref.C2), true
}

func builtinSum(vm *VM, args []Value) cell.CellValue {
	if st, ok := vm.rangeStatsArg(args); ok {
		if st.HasErr {
			return st.Err
		}
		if math.IsInf(st.Sum, 0) || math.IsNaN(st.Sum) {
			return cell.NewError(cell.ErrNum)
		}
		return cell.NewNumber(st.Sum)
	}
	r := vm.collectNumbers(args)
	if r.hasErr {
		return r.errVal
	}
	sum := 0.0
	for _, x := range r.nums {
		sum += x
	}
	if math.IsInf(sum, 0) || math.IsNaN(sum) {
		return cell.NewError(cell.ErrNum)
	}
	return cell.NewNumber(sum)
}

func builtinMin(vm *VM, args []Value) cell.CellValue {
	if st, ok := vm.rangeStatsArg(args); ok {
		if st.HasErr {
			return st.Err
		}
		if st.Count == 0 {
			return cell.NewNumber(0)
		}
		return cell.NewNumber(st.Min)
	}
	r := vm.collectNumbers(args)
	if r.hasErr {
		return r.errVal
	}
	if len(r.nums) == 0 {
		return cell.NewNumber(0)
	}
	m := r.nums[0]
	for _, x := range r.nums[1:] {
		if x < m {
			m = x
		}
	}
	return cell.NewNumber(m)
}

func builtinMax(vm *VM, args []Value) cell.CellValue {
	if st, ok := vm.rangeStatsArg(args); ok {
		if st.HasErr {
			return st.Err
		}
		if st.Count == 0 {
			return cell.NewNumber(0)
		}
		return cell.NewNumber(st.Max)
	}
	r := vm.collectNumbers(args)
	if r.hasErr {
		return r.errVal
	}
	if len(r.nums) == 0 {
		return cell.NewNumber(0)
	}
	m := r.nums[0]
	for _, x := range r.nums[1:] {
		if x > m {
			m = x
		}
	}
	return cell.NewNumber(m)
}

func builtinAverage(vm *VM, args []Value) cell.CellValue {
	if st, ok := vm.rangeStatsArg(args); ok {
		if st.HasErr {
			return st.Err
		}
		if st.Count == 0 {
			return cell.NewError(cell.ErrDiv0)
		}
		return cell.NewNumber(st.Sum / float64(st.Count))
	}
	r := vm.collectNumbers(args)
	if r.hasErr {
		return r.errVal
	}
	if len(r.nums) == 0 {
		return cell.NewError(cell.ErrDiv0)
	}
	sum := 0.0
	for _, x := range r.nums {
		sum += x
	}
	return cell.NewNumber(sum / float64(len(r.nums)))
}

func builtinCount(vm *VM, args []Value) cell.CellValue {
	if st, ok := vm.rangeStatsArg(args); ok {
		return cell.NewNumber(float64(st.Count))
	}
	n := 0
	for _, arg := range args {
		if arg.Ref != nil || vm.isArrayValue(arg.Val) {
			vm.eachCell(arg, func(c cell.CellValue) {
				if c.Type == cell.TypeNumber {
					n++
				}
			})
			continue
		}
		switch arg.Val.Type {
		case cell.TypeNumber, cell.TypeBool:
			n++
		case cell.TypeString:
			if _, ec := cell.ToNumber(arg.Val, vm.resolve); ec == cell.ErrNone {
				n++
			}
		}
	}
	return cell.NewNumber(float64(n))
}

func builtinCountA(vm *VM, args []Value) cell.CellValue {
	n := 0
	for _, arg := range args {
		if arg.Ref != nil || vm.isArrayValue(arg.Val) {
			vm.eachCell(arg, func(c cell.CellValue) {
				if c.Type != cell.TypeEmpty {
					n++
				}
			})
			continue
		}
		if arg.Val.Type != cell.TypeEmpty {
			n++
		}
	}
	return cell.NewNumber(float64(n))
}

func builtinAbs(vm *VM, args []Value) cell.CellValue {
	v := vm.scalar(args[0])
	if v.Type == cell.TypeError {
		return v
	}
	f, ec := cell.ToNumber(v, vm.resolve)
	if ec != cell.ErrNone {
		return cell.NewError(ec)
	}
	return cell.NewNumber(math.Abs(f))
}
