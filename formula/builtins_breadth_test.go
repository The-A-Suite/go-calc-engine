package formula

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
	"github.com/The-A-Suite/go-calc-engine/pkg/format"
)

func TestEngineeringFunctions(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantNum(t, run(t, in, src, `=BITAND(13,25)`), 9)
	wantNum(t, run(t, in, src, `=BITOR(13,25)`), 29)
	wantNum(t, run(t, in, src, `=BITXOR(13,25)`), 20)
	wantNum(t, run(t, in, src, `=BITLSHIFT(4,2)`), 16)
	wantNum(t, run(t, in, src, `=BITRSHIFT(13,2)`), 3)
	wantErr(t, run(t, in, src, `=BITAND(-1,1)`), cell.ErrNum)
	wantErr(t, run(t, in, src, `=BITLSHIFT(1,54)`), cell.ErrNum)

	wantNum(t, run(t, in, src, `=BIN2DEC("1100100")`), 100)
	wantNum(t, run(t, in, src, `=BIN2DEC("1111111111")`), -1)
	wantString(t, in, run(t, in, src, `=DEC2BIN(-1)`), "1111111111")
	wantString(t, in, run(t, in, src, `=DEC2BIN(9,4)`), "1001")
	wantErr(t, run(t, in, src, `=DEC2BIN(9,2)`), cell.ErrNum)
	wantNum(t, run(t, in, src, `=HEX2DEC("FF")`), 255)
	wantNum(t, run(t, in, src, `=HEX2DEC("FFFFFFFFFF")`), -1)
	wantString(t, in, run(t, in, src, `=DEC2HEX(255,4)`), "00FF")
	wantString(t, in, run(t, in, src, `=DEC2OCT(100)`), "144")
	wantNum(t, run(t, in, src, `=OCT2DEC("144")`), 100)
	wantString(t, in, run(t, in, src, `=BIN2HEX("1111111111")`), "FFFFFFFFFF")
	wantErr(t, run(t, in, src, `=HEX2BIN("200")`), cell.ErrNum)
	wantString(t, in, run(t, in, src, `=HEX2BIN("1FF")`), "111111111")
	wantString(t, in, run(t, in, src, `=OCT2HEX("7777777777")`), "FFFFFFFFFF")
	wantString(t, in, run(t, in, src, `=BIN2OCT("1010")`), "12")
	wantString(t, in, run(t, in, src, `=BIN2OCT("1111111111")`), "7777777777")
	wantString(t, in, run(t, in, src, `=BIN2OCT("1010",4)`), "0012")
	wantErr(t, run(t, in, src, `=BIN2OCT("2")`), cell.ErrNum)
	wantString(t, in, run(t, in, src, `=HEX2OCT("FF")`), "377")
	wantString(t, in, run(t, in, src, `=HEX2OCT("FFFFFFFFFF")`), "7777777777")
	wantString(t, in, run(t, in, src, `=HEX2OCT("FF",4)`), "0377")
	wantErr(t, run(t, in, src, `=HEX2OCT("GG")`), cell.ErrNum)
	wantString(t, in, run(t, in, src, `=OCT2BIN("12")`), "1010")
	wantString(t, in, run(t, in, src, `=OCT2BIN("7777777777")`), "1111111111")
	wantString(t, in, run(t, in, src, `=OCT2BIN("12",8)`), "00001010")
	wantErr(t, run(t, in, src, `=OCT2BIN("8")`), cell.ErrNum)

	wantString(t, in, run(t, in, src, `=COMPLEX(3,4)`), "3+4i")
	wantString(t, in, run(t, in, src, `=COMPLEX(3,-4,"j")`), "3-4j")
	wantErr(t, run(t, in, src, `=COMPLEX(3,4,"k")`), cell.ErrValue)
	wantNum(t, run(t, in, src, `=IMABS("3+4i")`), 5)
	wantNum(t, run(t, in, src, `=IMREAL("3+4i")`), 3)
	wantNum(t, run(t, in, src, `=IMAGINARY("3+4i")`), 4)
	wantString(t, in, run(t, in, src, `=IMCONJUGATE("3+4i")`), "3-4i")
	wantString(t, in, run(t, in, src, `=IMSUM("3+4i","5-3i")`), "8+i")
	wantString(t, in, run(t, in, src, `=IMSUB("3+4i","1+2i")`), "2+2i")
	wantString(t, in, run(t, in, src, `=IMPRODUCT("3+4i","1-2i")`), "11-2i")
	wantString(t, in, run(t, in, src, `=IMPOWER("3+4i",2)`), "-7+24i")
	wantApprox(t, run(t, in, src, `=IMREAL(IMEXP("i"))`), math.Cos(1), 1e-12)
	wantApprox(t, run(t, in, src, `=IMAGINARY(IMEXP("i"))`), math.Sin(1), 1e-12)
	wantApprox(t, run(t, in, src, `=IMREAL(IMDIV("3+4i","1+2i"))`), 2.2, 1e-12)
	wantApprox(t, run(t, in, src, `=IMAGINARY(IMDIV("3+4i","1+2i"))`), -0.4, 1e-12)
	wantApprox(t, run(t, in, src, `=IMREAL(IMSQRT("3+4i"))`), 2, 1e-12)
	wantErr(t, run(t, in, src, `=IMARGUMENT("0")`), cell.ErrDiv0)
	wantString(t, in, run(t, in, src, `=IMLN("1")`), "0")
	wantApprox(t, run(t, in, src, `=IMAGINARY(IMLN("1+i"))`), math.Pi/4, 1e-12)
	wantString(t, in, run(t, in, src, `=IMLOG10("100")`), "2")
	wantApprox(t, run(t, in, src, `=IMAGINARY(IMLOG10("100i"))`), math.Pi/(2*math.Ln10), 1e-12)
	wantString(t, in, run(t, in, src, `=IMLOG2("8")`), "3")
	wantApprox(t, run(t, in, src, `=IMAGINARY(IMLOG2("8i"))`), math.Pi/(2*math.Ln2), 1e-12)
	wantString(t, in, run(t, in, src, `=IMCOS("0")`), "1")
	wantApprox(t, run(t, in, src, `=IMREAL(IMCOS("i"))`), math.Cosh(1), 1e-12)
	wantString(t, in, run(t, in, src, `=IMSIN("0")`), "0")
	wantApprox(t, run(t, in, src, `=IMAGINARY(IMSIN("i"))`), math.Sinh(1), 1e-12)
	wantString(t, in, run(t, in, src, `=IMTAN("0")`), "0")
	wantApprox(t, run(t, in, src, `=IMREAL(IMTAN("1"))`), math.Tan(1), 1e-12)

	wantApprox(t, run(t, in, src, `=BESSELJ(1,0)`), 0.7651976865579666, 1e-9)
	wantApprox(t, run(t, in, src, `=BESSELJ(1,1)`), 0.4400505857449335, 1e-9)
	wantApprox(t, run(t, in, src, `=BESSELI(1,0)`), 1.2660658777520082, 1e-9)
	wantApprox(t, run(t, in, src, `=BESSELI(1,1)`), 0.565159103992485, 1e-9)
	wantApprox(t, run(t, in, src, `=BESSELY(1,0)`), 0.08825696421567697, 1e-7)
	wantApprox(t, run(t, in, src, `=BESSELY(1,1)`), -0.7812128213002888, 1e-7)
	wantApprox(t, run(t, in, src, `=BESSELK(1,0)`), 0.42102443824070834, 1e-7)
	wantApprox(t, run(t, in, src, `=BESSELK(1,1)`), 0.6019072301972346, 1e-7)
	wantErr(t, run(t, in, src, `=BESSELJ(1,-1)`), cell.ErrNum)
	wantErr(t, run(t, in, src, `=BESSELY(0,1)`), cell.ErrNum)

	wantApprox(t, run(t, in, src, `=ERF(0.5)`), 0.5204998778130465, 1e-12)
	wantApprox(t, run(t, in, src, `=ERF(0,1)`), 0.8427007929497149, 1e-12)
	wantApprox(t, run(t, in, src, `=ERF.PRECISE(0.5)`), 0.5204998778130465, 1e-12)
	wantApprox(t, run(t, in, src, `=ERFC(0)`), 1, 1e-12)
	wantNum(t, run(t, in, src, `=ERFC.PRECISE(0)`), 1)
	wantApprox(t, run(t, in, src, `=ERFC.PRECISE(1)`), math.Erfc(1), 1e-12)
	wantNum(t, run(t, in, src, `=DELTA(1,1)`), 1)
	wantNum(t, run(t, in, src, `=DELTA(1,2)`), 0)
	wantNum(t, run(t, in, src, `=GESTEP(5,4)`), 1)
	wantNum(t, run(t, in, src, `=GESTEP(5)`), 1)
	wantNum(t, run(t, in, src, `=GESTEP(-1)`), 0)

	wantApprox(t, run(t, in, src, `=CONVERT(1,"lbm","kg")`), 0.45359237, 1e-12)
	wantApprox(t, run(t, in, src, `=CONVERT(100,"C","F")`), 212, 1e-9)
	wantNum(t, run(t, in, src, `=CONVERT(1,"km","m")`), 1000)
	wantNum(t, run(t, in, src, `=CONVERT(1,"day","hr")`), 24)
	wantErr(t, run(t, in, src, `=CONVERT(1,"m","kg")`), cell.ErrNA)
	wantApprox(t, run(t, in, src, `=CONVERT(1,"btu","J")`), 1055.05585262, 1e-6)
}

func TestMathExtrasAndMatrix(t *testing.T) {
	in := intern.New()
	str := func(s string) cell.CellValue { return cell.NewString(in.Intern(s)) }
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(2), cell.MakeCoord(0, 0, 1): cell.NewNumber(6),
		cell.MakeCoord(0, 1, 0): cell.NewNumber(3), cell.MakeCoord(0, 1, 1): cell.NewNumber(5),
		cell.MakeCoord(0, 2, 0): cell.NewNumber(9), cell.MakeCoord(0, 2, 1): cell.NewNumber(11),
	}
	wantNum(t, run(t, in, src, `=SUMSQ(3,4)`), 25)
	wantNum(t, run(t, in, src, `=SUMX2MY2(A1:A3,B1:B3)`), -88)
	wantNum(t, run(t, in, src, `=SUMX2PY2(A1:A3,B1:B3)`), 276)
	wantNum(t, run(t, in, src, `=SUMXMY2(A1:A3,B1:B3)`), 24)
	wantNum(t, run(t, in, src, `=SERIESSUM(2,0,1,{1,2,3})`), 17)
	wantApprox(t, run(t, in, src, `=SQRTPI(1)`), math.Sqrt(math.Pi), 1e-12)
	wantErr(t, run(t, in, src, `=SQRTPI(-1)`), cell.ErrNum)
	wantApprox(t, run(t, in, src, `=MULTINOMIAL(2,3,4)`), 1260, 1e-9)
	wantApprox(t, run(t, in, src, `=COMBINA(4,3)`), 20, 1e-9)
	wantNum(t, run(t, in, src, `=PERMUTATIONA(3,2)`), 9)

	wantNum(t, run(t, in, src, `=ISO.CEILING(4.3,2)`), 6)
	wantNum(t, run(t, in, src, `=CEILING.PRECISE(-4.3,2)`), -4)
	wantNum(t, run(t, in, src, `=FLOOR.PRECISE(-4.3,2)`), -6)

	wantApprox(t, run(t, in, src, `=ASINH(1)`), math.Asinh(1), 1e-12)
	wantApprox(t, run(t, in, src, `=ACOSH(2)`), math.Acosh(2), 1e-12)
	wantApprox(t, run(t, in, src, `=ATANH(0.5)`), math.Atanh(0.5), 1e-12)
	wantApprox(t, run(t, in, src, `=ACOT(1)`), math.Pi/4, 1e-12)
	wantApprox(t, run(t, in, src, `=ACOT(-1)`), 3*math.Pi/4, 1e-12)
	wantApprox(t, run(t, in, src, `=ACOTH(2)`), 0.5*math.Log(3), 1e-12)
	wantApprox(t, run(t, in, src, `=ASEC(2)`), math.Pi/3, 1e-12)
	wantApprox(t, run(t, in, src, `=ASECH(0.5)`), math.Acosh(2), 1e-12)
	wantApprox(t, run(t, in, src, `=COT(PI()/4)`), 1, 1e-12)
	wantNum(t, run(t, in, src, `=SEC(0)`), 1)
	wantNum(t, run(t, in, src, `=CSC(PI()/2)`), 1)
	wantApprox(t, run(t, in, src, `=COTH(1)`), 1/math.Tanh(1), 1e-12)
	wantApprox(t, run(t, in, src, `=SECH(1)`), 1/math.Cosh(1), 1e-12)
	wantApprox(t, run(t, in, src, `=CSCH(1)`), 1/math.Sinh(1), 1e-12)
	wantErr(t, run(t, in, src, `=ATANH(1)`), cell.ErrNum)
	wantApprox(t, run(t, in, src, `=TAN(PI()/4)`), 1, 1e-12)
	wantApprox(t, run(t, in, src, `=ATAN(1)`), math.Pi/4, 1e-12)
	wantApprox(t, run(t, in, src, `=SINH(1)`), math.Sinh(1), 1e-12)
	wantApprox(t, run(t, in, src, `=COSH(1)`), math.Cosh(1), 1e-12)
	wantApprox(t, run(t, in, src, `=TANH(1)`), math.Tanh(1), 1e-12)

	wantNum(t, run(t, in, src, `=MDETERM({1,2;3,4})`), -2)
	wantApprox(t, run(t, in, src, `=MDETERM(MINVERSE({4,7;2,6}))`), 0.1, 1e-9)
	wantErr(t, run(t, in, src, `=MDETERM({1,2,3;4,5,6})`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=MINVERSE({1,2;2,4})`), cell.ErrValue)
	_ = str
}

func TestStatisticsDistributionsAndTests(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantApprox(t, run(t, in, src, `=BETA.DIST(0.5,2,2,TRUE)`), 0.5, 1e-12)
	wantApprox(t, run(t, in, src, `=BETA.DIST(0.5,2,2,FALSE)`), 1.5, 1e-12)
	wantApprox(t, run(t, in, src, `=BETA.INV(0.5,2,2)`), 0.5, 1e-12)
	wantApprox(t, run(t, in, src, `=BETA.INV(BETA.DIST(0.3,2,5,TRUE),2,5)`), 0.3, 1e-9)

	wantApprox(t, run(t, in, src, `=BINOM.DIST(6,10,0.5,FALSE)`), 210.0/1024.0, 1e-12)
	wantApprox(t, run(t, in, src, `=BINOM.DIST(6,10,0.5,TRUE)`), 848.0/1024.0, 1e-12)
	wantNum(t, run(t, in, src, `=BINOM.INV(10,0.5,0.5)`), 5)
	wantApprox(t, run(t, in, src, `=BINOM.DIST.RANGE(10,0.5,4,6)`), 672.0/1024.0, 1e-12)

	wantApprox(t, run(t, in, src, `=CHISQ.INV(0.95,1)`), 3.841458820694124, 1e-8)
	wantApprox(t, run(t, in, src, `=CHISQ.INV.RT(0.05,1)`), 3.841458820694124, 1e-8)
	wantApprox(t, run(t, in, src, `=CHISQ.DIST.RT(CHISQ.INV(0.95,1),1)`), 0.05, 1e-9)
	wantApprox(t, run(t, in, src, `=CHISQ.TEST({10,20},{12,18})`),
		math.Erfc(math.Sqrt(0.5555555555555556/2)), 1e-9)
	wantErr(t, run(t, in, src, `=CHISQ.TEST({10,20},{12})`), cell.ErrNA)

	wantApprox(t, run(t, in, src, `=CONFIDENCE.NORM(0.05,2.5,50)`), 0.6929519121748391, 1e-9)
	wantApprox(t, run(t, in, src, `=CONFIDENCE.T(0.05,2.5,50)-T.INV.2T(0.05,49)*2.5/SQRT(50)`), 0, 1e-9)

	wantApprox(t, run(t, in, src, `=EXPON.DIST(1,0.5,TRUE)`), 1-math.Exp(-0.5), 1e-12)
	wantApprox(t, run(t, in, src, `=EXPON.DIST(1,0.5,FALSE)`), 0.5*math.Exp(-0.5), 1e-12)

	wantApprox(t, run(t, in, src, `=F.DIST(F.INV(0.7,3,8),3,8,TRUE)`), 0.7, 1e-9)
	wantApprox(t, run(t, in, src, `=F.INV.RT(0.3,3,8)-F.INV(0.7,3,8)`), 0, 1e-9)
	wantApprox(t, run(t, in, src, `=F.DIST.RT(F.INV(0.7,3,8),3,8)`), 0.3, 1e-9)
	wantErr(t, run(t, in, src, `=F.TEST({1},{2})`), cell.ErrDiv0)

	wantNum(t, run(t, in, src, `=GAMMA(5)`), 24)
	wantApprox(t, run(t, in, src, `=GAMMALN(5)`), math.Log(24), 1e-12)
	wantApprox(t, run(t, in, src, `=GAMMALN.PRECISE(5)`), math.Log(24), 1e-12)
	wantApprox(t, run(t, in, src, `=GAMMA.DIST(2,3,2,TRUE)`), 1-2.5/math.E, 1e-12)
	wantApprox(t, run(t, in, src, `=GAMMA.INV(GAMMA.DIST(2,3,2,TRUE),3,2)`), 2, 1e-8)

	wantApprox(t, run(t, in, src, `=HYPGEOM.DIST(1,4,8,20,TRUE)`), 0.46542827657378744, 1e-9)
	wantApprox(t, run(t, in, src, `=LOGNORM.DIST(2,0,1,TRUE)-NORM.DIST(LN(2),0,1,TRUE)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=LOGNORM.INV(0.8,0,1)`), math.Exp(normalInv(0.8)), 1e-9)

	negPdf := 1001 * math.Pow(0.25, 5) * math.Pow(0.75, 10)
	wantApprox(t, run(t, in, src, `=NEGBINOM.DIST(10,5,0.25,FALSE)`), negPdf, 1e-12)
	wantApprox(t, run(t, in, src, `=POISSON.DIST(2,5,FALSE)`), math.Exp(-5)*25/2, 1e-12)
	wantApprox(t, run(t, in, src, `=POISSON.DIST(2,5,TRUE)`), math.Exp(-5)*(1+5+12.5), 1e-12)

	wantApprox(t, run(t, in, src, `=T.DIST.RT(T.INV(0.975,10),10)`), 0.025, 1e-6)
	wantApprox(t, run(t, in, src, `=T.DIST.2T(T.INV.2T(0.05,10),10)`), 0.05, 1e-6)
	wantApprox(t, run(t, in, src, `=T.TEST({1,2,3,4},{2,4,5,8},2,1)-2*T.TEST({1,2,3,4},{2,4,5,8},1,1)`), 0, 1e-12)
	wantErr(t, run(t, in, src, `=T.TEST({1,2},{2,3},3,1)`), cell.ErrNum)

	wantApprox(t, run(t, in, src, `=WEIBULL.DIST(105,20,100,TRUE)`), 1-math.Exp(-math.Pow(1.05, 20)), 1e-12)
	wantApprox(t, run(t, in, src, `=Z.TEST({3,6,7,8,6,5,4,2,1,9},4)- (1-NORM.S.DIST((AVERAGE(3,6,7,8,6,5,4,2,1,9)-4)/(STDEV(3,6,7,8,6,5,4,2,1,9)/SQRT(10)),TRUE))`), 0, 1e-12)

	wantApprox(t, run(t, in, src, `=FISHER(0.75)`), 0.9729550745276566, 1e-12)
	wantApprox(t, run(t, in, src, `=FISHERINV(FISHER(0.75))`), 0.75, 1e-12)

	wantApprox(t, run(t, in, src, `=FORECAST.ETS(6,{10,20,30,40,50},{1,2,3,4,5})`), 60, 5)
	wantNum(t, run(t, in, src, `=FORECAST.ETS.SEASONALITY({10,20,30,40,50},{1,2,3,4,5})`), 1)
	wantNum(t, run(t, in, src, `=FORECAST.ETS.STAT({10,20,30,40,50},{1,2,3,4,5},1)`), 0.3)
	wantErr(t, run(t, in, src, `=FORECAST.ETS(6,{10,20,30,40,50},{1,2,3,4,5},0,2)`), cell.ErrNum)
	wantErr(t, run(t, in, src, `=FORECAST.ETS(6,{10,20,30,40,50},{1,2,3,4,5},0,1,8)`), cell.ErrNum)
	wantNum(t, run(t, in, src, `=FORECAST.ETS.CONFINT(6,{10,20,30,40,50},{1,2,3,4,5})`), 0)
	wantNum(t, run(t, in, src, `=FORECAST.ETS.CONFINT(6,{10,20,30,40,50},{1,2,3,4,5},0.9)`), 0)
	conf := run(t, in, src, `=FORECAST.ETS.CONFINT(6,{10,20,15,40,35},{1,2,3,4,5},0.95,1)`)
	if conf.Type != cell.TypeNumber || conf.Num <= 0 {
		t.Fatalf("FORECAST.ETS.CONFINT noisy = %+v, want positive width", conf)
	}
	wantErr(t, run(t, in, src, `=FORECAST.ETS.CONFINT(6,{1,2},{1,2,3})`), cell.ErrNA)
	wantErr(t, run(t, in, src, `=FORECAST.ETS.CONFINT(6,{10,20,30},{1,2,3},0)`), cell.ErrNum)
	wantErr(t, run(t, in, src, `=FORECAST.ETS.CONFINT(6,{10,20,30},{1,2,3},1)`), cell.ErrNum)
}

func TestStatisticsDescriptiveRegressionAndAliases(t *testing.T) {
	in := intern.New()
	str := func(s string) cell.CellValue { return cell.NewString(in.Intern(s)) }
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(1),
		cell.MakeCoord(0, 1, 0): cell.NewNumber(2),
		cell.MakeCoord(0, 2, 0): cell.NewNumber(3),
		cell.MakeCoord(0, 3, 0): cell.NewNumber(4),
		cell.MakeCoord(0, 4, 0): cell.NewNumber(5),
		// Data and bins for FREQUENCY.
		cell.MakeCoord(0, 0, 3): cell.NewNumber(1), cell.MakeCoord(0, 1, 3): cell.NewNumber(2),
		cell.MakeCoord(0, 2, 3): cell.NewNumber(3), cell.MakeCoord(0, 3, 3): cell.NewNumber(4),
		cell.MakeCoord(0, 4, 3): cell.NewNumber(5), cell.MakeCoord(0, 5, 3): cell.NewNumber(6),
		cell.MakeCoord(0, 6, 3): cell.NewNumber(7), cell.MakeCoord(0, 7, 3): cell.NewNumber(8),
		cell.MakeCoord(0, 8, 3): cell.NewNumber(9), cell.MakeCoord(0, 9, 3): cell.NewNumber(10),
		cell.MakeCoord(0, 0, 5): cell.NewNumber(3), cell.MakeCoord(0, 1, 5): cell.NewNumber(6),
		cell.MakeCoord(0, 2, 5): cell.NewNumber(9),
		// STEYX input in G/H.
		cell.MakeCoord(0, 0, 7): cell.NewNumber(1), cell.MakeCoord(0, 0, 8): cell.NewNumber(1),
		cell.MakeCoord(0, 1, 7): cell.NewNumber(2), cell.MakeCoord(0, 1, 8): cell.NewNumber(2),
		cell.MakeCoord(0, 2, 7): cell.NewNumber(3), cell.MakeCoord(0, 2, 8): cell.NewNumber(3),
		cell.MakeCoord(0, 3, 7): cell.NewNumber(4), cell.MakeCoord(0, 3, 8): cell.NewNumber(3),
	}
	_ = str
	wantApprox(t, run(t, in, src, `=GEOMEAN(4,9)`), 6, 1e-12)
	wantApprox(t, run(t, in, src, `=HARMEAN(4,9)`), 72.0/13.0, 1e-12)
	wantApprox(t, run(t, in, src, `=TRIMMEAN(A1:A5,0.4)`), 3, 1e-12)
	wantApprox(t, run(t, in, src, `=SKEW(1,2,3,4,5)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=SKEW.P(1,2,3,4,5)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=KURT(1,2,3,4,5)`), -1.2, 1e-12)
	wantApprox(t, run(t, in, src, `=STANDARDIZE(42,40,1.5)`), 4.0/3.0, 1e-12)
	wantNum(t, run(t, in, src, `=PERCENTRANK.INC(A1:A5,3)`), 0.5)
	wantApprox(t, run(t, in, src, `=PERCENTRANK.INC(A1:A5,2.5)`), 0.375, 1e-12)
	wantNum(t, run(t, in, src, `=PERCENTRANK.EXC(A1:A5,3)`), 0.5)
	wantApprox(t, run(t, in, src, `=PERCENTRANK.EXC(A1:A5,2.5)`), 0.416, 1e-12)
	wantErr(t, run(t, in, src, `=PERCENTRANK.INC(A1:A5,6)`), cell.ErrNA)

	freq := evalArray(t, in, src, `=FREQUENCY(D1:D10,F1:F3)`)
	if len(freq.Data) != 4 || freq.Data[0].Num != 3 || freq.Data[1].Num != 3 ||
		freq.Data[2].Num != 3 || freq.Data[3].Num != 1 {
		t.Fatalf("FREQUENCY = %+v", freq.Data)
	}

	wantApprox(t, run(t, in, src, `=INDEX(LINEST({2,4,6,8},{1,2,3,4}),1,1)`), 2, 1e-12)
	wantApprox(t, run(t, in, src, `=INDEX(LINEST({2,4,6,8},{1,2,3,4}),1,2)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=INDEX(LINEST({2,4,6,8},{1,2,3,4},TRUE,TRUE),3,1)`), 1, 1e-12)
	wantApprox(t, run(t, in, src, `=INDEX(LINEST({2,4,6,8},{1,2,3,4},TRUE,TRUE),4,2)`), 2, 1e-12)
	wantApprox(t, run(t, in, src, `=INDEX(LOGEST({6,18,54,162},{1,2,3,4}),1,1)`), 3, 1e-9)
	wantApprox(t, run(t, in, src, `=INDEX(LOGEST({6,18,54,162},{1,2,3,4}),1,2)`), 2, 1e-9)
	wantApprox(t, run(t, in, src, `=SUM(TREND({2,4,6,8},{1,2,3,4},{5,6}))`), 22, 1e-9)
	wantApprox(t, run(t, in, src, `=SUM(GROWTH({2,4,8,16},{1,2,3,4},{5,6}))`), 96, 1e-6)
	wantApprox(t, run(t, in, src, `=STEYX(I1:I4,H1:H4)`), math.Sqrt(0.15), 1e-9)

	// Legacy aliases.
	wantApprox(t, run(t, in, src, `=STDEV(1,2,3,4,5)-STDEV.S(1,2,3,4,5)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=STDEVP(1,2,3,4,5)-STDEV.P(1,2,3,4,5)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=VAR(1,2,3,4,5)-VAR.S(1,2,3,4,5)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=VARP(1,2,3,4,5)-VAR.P(1,2,3,4,5)`), 0, 1e-12)
	wantNum(t, run(t, in, src, `=MODE(1,2,2,3)`), 2)
	wantNum(t, run(t, in, src, `=RANK(3,{1,2,3,4})`), 2)
	wantNum(t, run(t, in, src, `=PERCENTILE(A1:A5,0.5)`), 3)
	wantNum(t, run(t, in, src, `=QUARTILE(A1:A5,1)`), 2)
	wantNum(t, run(t, in, src, `=PERCENTRANK(A1:A5,3)`), 0.5)
	wantApprox(t, run(t, in, src, `=COVAR({1,2,3},{2,4,6})`), 4.0/3.0, 1e-12)
	wantApprox(t, run(t, in, src, `=FORECAST(5,{2,4,6,8},{1,2,3,4})`), 10, 1e-9)
	wantApprox(t, run(t, in, src, `=NORMDIST(0,0,1,TRUE)`), 0.5, 1e-12)
	wantApprox(t, run(t, in, src, `=NORMSDIST(0)`), 0.5, 1e-12)
	wantNum(t, run(t, in, src, `=NORMINV(0.5,0,1)`), 0)
	wantNum(t, run(t, in, src, `=NORMSINV(0.5)`), 0)
	wantApprox(t, run(t, in, src, `=TINV(0.05,10)-T.INV.2T(0.05,10)`), 0, 1e-9)
	wantApprox(t, run(t, in, src, `=TDIST(2.228138851986274,10,2)`), 0.05, 1e-4)
	wantApprox(t, run(t, in, src, `=CHIINV(0.05,1)-CHISQ.INV.RT(0.05,1)`), 0, 1e-8)
	wantApprox(t, run(t, in, src, `=CHIDIST(3.841458820694124,1)`), 0.05, 1e-8)
	wantApprox(t, run(t, in, src, `=FINV(0.05,3,8)-F.INV.RT(0.05,3,8)`), 0, 1e-8)
	wantApprox(t, run(t, in, src, `=FDIST(2,3,8)-F.DIST.RT(2,3,8)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=BINOMDIST(6,10,0.5,FALSE)-BINOM.DIST(6,10,0.5,FALSE)`), 0, 1e-12)
	wantNum(t, run(t, in, src, `=CRITBINOM(10,0.5,0.5)`), 5)
	wantApprox(t, run(t, in, src, `=POISSON(2,5,FALSE)-POISSON.DIST(2,5,FALSE)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=EXPONDIST(1,0.5,TRUE)-EXPON.DIST(1,0.5,TRUE)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=WEIBULL(105,20,100,TRUE)-WEIBULL.DIST(105,20,100,TRUE)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=LOGNORMDIST(2,0,1)-LOGNORM.DIST(2,0,1,TRUE)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=LOGINV(0.8,0,1)-LOGNORM.INV(0.8,0,1)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=GAMMADIST(2,3,2,TRUE)-GAMMA.DIST(2,3,2,TRUE)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=GAMMAINV(0.4,3,2)-GAMMA.INV(0.4,3,2)`), 0, 1e-9)
	wantApprox(t, run(t, in, src, `=HYPGEOMDIST(1,4,8,20)-HYPGEOM.DIST(1,4,8,20,FALSE)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=NEGBINOMDIST(10,5,0.25)-NEGBINOM.DIST(10,5,0.25,FALSE)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=BETADIST(0.5,2,2)-BETA.DIST(0.5,2,2,TRUE)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=BETAINV(0.5,2,2)-BETA.INV(0.5,2,2)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=CONFIDENCE(0.05,2.5,50)-CONFIDENCE.NORM(0.05,2.5,50)`), 0, 1e-12)
	wantApprox(t, run(t, in, src, `=STDEVA(1,2,TRUE)`), math.Sqrt(1.0/3.0), 1e-12)
	wantApprox(t, run(t, in, src, `=VARA(1,2,TRUE)`), 1.0/3.0, 1e-12)
	wantApprox(t, run(t, in, src, `=STDEVPA(1,2,TRUE)`), math.Sqrt(2.0/9.0), 1e-12)
	wantApprox(t, run(t, in, src, `=VARPA(1,2,TRUE)`), 2.0/9.0, 1e-12)
}

func TestFinancialBondAndLoanFunctions(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantApprox(t, run(t, in, src, `=PRICE(DATE(2020,1,1),DATE(2022,1,1),0.05,0.05,100,2,0)`), 100, 1e-9)
	wantApprox(t, run(t, in, src, `=YIELD(DATE(2020,1,1),DATE(2022,1,1),0.05,PRICE(DATE(2020,1,1),DATE(2022,1,1),0.05,0.06,100,2,0),100,2,0)`), 0.06, 1e-7)
	wantNum(t, run(t, in, src, `=COUPNCD(DATE(2020,3,1),DATE(2022,1,1),2,0)-DATE(2020,7,1)`), 0)
	wantNum(t, run(t, in, src, `=COUPPCD(DATE(2020,3,1),DATE(2022,1,1),2,0)-DATE(2020,1,1)`), 0)
	wantNum(t, run(t, in, src, `=COUPNUM(DATE(2020,3,1),DATE(2022,1,1),2,0)`), 4)
	wantNum(t, run(t, in, src, `=COUPDAYS(DATE(2020,3,1),DATE(2022,1,1),2,0)`), 180)
	wantNum(t, run(t, in, src, `=COUPDAYBS(DATE(2020,3,1),DATE(2022,1,1),2,0)`), 60)
	wantNum(t, run(t, in, src, `=COUPDAYSNC(DATE(2020,3,1),DATE(2022,1,1),2,0)`), 120)

	wantApprox(t, run(t, in, src, `=DURATION(DATE(2020,1,1),DATE(2022,1,1),0,0.04,2,0)`), 2, 1e-9)
	wantApprox(t, run(t, in, src, `=MDURATION(DATE(2020,1,1),DATE(2022,1,1),0,0.04,2,0)`), 2.0/1.02, 1e-9)

	wantApprox(t, run(t, in, src, `=ACCRINT(DATE(2020,1,1),DATE(2020,7,1),DATE(2020,4,1),0.1,1000,2,0)`), 25, 1e-9)
	wantApprox(t, run(t, in, src, `=ACCRINTM(DATE(2020,1,1),DATE(2020,4,1),0.1,1000,0)`), 25, 1e-9)
	wantApprox(t, run(t, in, src, `=AMORDEGRC(10000,DATE(2019,6,30),DATE(2019,12,31),1000,0,0.2,4)`), 2000, 1e-9)
	wantNum(t, run(t, in, src, `=AMORDEGRC(50000,DATE(2003,1,1),DATE(2003,12,31),500,1,0.15,1)`), 11738)
	wantApprox(t, run(t, in, src, `=AMORLINC(50000,DATE(2003,1,1),DATE(2003,12,31),500,1,0.15,1)`), 7500, 1e-9)
	wantErr(t, run(t, in, src, `=AMORLINC(100,DATE(2003,1,1),DATE(2005,12,31),500,1,0.15,1)`), cell.ErrNum)

	wantApprox(t, run(t, in, src, `=TBILLPRICE(DATE(2020,1,1),DATE(2020,4,1),0.05)`), 100*(1-0.05*91.0/360.0), 1e-9)
	wantApprox(t, run(t, in, src, `=TBILLEQ(DATE(2020,1,1),DATE(2020,4,1),0.05)`), 365*0.05/(360-0.05*91), 1e-9)
	wantApprox(t, run(t, in, src, `=TBILLYIELD(DATE(2020,1,1),DATE(2020,4,1),98.73611111111111)`), (100-98.73611111111111)/98.73611111111111*360/91, 1e-9)

	wantApprox(t, run(t, in, src, `=CUMIPMT(0.1/12,360,100000,1,12,0)+CUMPRINC(0.1/12,360,100000,1,12,0)-PMT(0.1/12,360,100000)*12`), 0, 1e-8)
	wantApprox(t, run(t, in, src, `=ISPMT(0.1,1,4,1000)`), -75, 1e-9)
	wantApprox(t, run(t, in, src, `=PDURATION(0.05,100,200)`), math.Log(2)/math.Log1p(0.05), 1e-12)
	wantApprox(t, run(t, in, src, `=RRI(10,100,200)`), math.Pow(2, 0.1)-1, 1e-12)
	wantApprox(t, run(t, in, src, `=FVSCHEDULE(100,{0.05,0.1})`), 115.5, 1e-12)

	wantApprox(t, run(t, in, src, `=ODDLYIELD(DATE(2020,1,1),DATE(2022,1,1),DATE(2021,7,1),0.05,ODDLPRICE(DATE(2020,1,1),DATE(2022,1,1),DATE(2021,7,1),0.05,0.06,100,2,0),100,2,0)`), 0.06, 1e-5)
	wantApprox(t, run(t, in, src, `=ODDFYIELD(DATE(2020,1,1),DATE(2022,1,1),DATE(2019,7,1),DATE(2020,7,1),0.05,ODDFPRICE(DATE(2020,1,1),DATE(2022,1,1),DATE(2019,7,1),DATE(2020,7,1),0.05,0.06,100,2,0),100,2,0)`), 0.06, 1e-5)
	wantApprox(t, run(t, in, src, `=ODDFPRICE(DATE(2008,11,11),DATE(2021,3,1),DATE(2008,10,15),DATE(2009,3,1),0.0785,0.0625,100,2,1)`), 113.60, 0.01)
	wantApprox(t, run(t, in, src, `=ODDLPRICE(DATE(2008,2,7),DATE(2008,6,15),DATE(2007,10,15),0.0375,0.0405,100,2,0)`), 99.88, 0.01)
	wantErr(t, run(t, in, src, `=ODDFPRICE(DATE(2020,7,1),DATE(2022,1,1),DATE(2019,7,1),DATE(2020,7,1),0.05,0.06,100,2,0)`), cell.ErrNum)
	wantErr(t, run(t, in, src, `=ODDFPRICE(DATE(2020,1,1),DATE(2022,1,1),DATE(2020,2,1),DATE(2020,7,1),0.05,0.06,100,2,0)`), cell.ErrNum)
	wantErr(t, run(t, in, src, `=ODDFPRICE(DATE(2020,1,1),DATE(2022,1,1),DATE(2020,1,1),DATE(2020,7,1),0.05,0.06,100,2,0)`), cell.ErrNum)
	wantErr(t, run(t, in, src, `=ODDLPRICE(DATE(2020,1,1),DATE(2022,1,1),DATE(2022,1,1),0.05,0.06,100,2,0)`), cell.ErrNum)
	wantApprox(t, run(t, in, src, `=YIELDMAT(DATE(2020,1,1),DATE(2020,7,1),DATE(2019,7,1),0.05,PRICEMAT(DATE(2020,1,1),DATE(2020,7,1),DATE(2019,7,1),0.05,0.06,0),0)-0.06`), 0, 1e-9)
	wantErr(t, run(t, in, src, `=STOCKHISTORY("AAPL",DATE(2020,1,1))`), cell.ErrConnect)
}

func TestAmorDegrcExcelParity(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	periods := []struct {
		period int
		want   float64
	}{
		{0, 330}, {1, 776}, {2, 485}, {3, 303}, {4, 190}, {5, 158}, {6, 0}, {7, 0},
	}
	for _, tc := range periods {
		f := `=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),300,` +
			strconv.Itoa(tc.period) + `,0.15,1)`
		wantNum(t, run(t, in, src, f), tc.want)
	}
	for _, tc := range []struct {
		period int
		want   float64
	}{
		{0, 330}, {1, 776}, {2, 485}, {3, 303}, {4, 190}, {5, 158}, {6, 158}, {7, 0},
	} {
		f := `=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),0,` +
			strconv.Itoa(tc.period) + `,0.15,1)`
		wantNum(t, run(t, in, src, f), tc.want)
	}

	wantNum(t, run(t, in, src, `=AMORDEGRC(9940.54,DATE(2019,3,31),DATE(2020,3,30),4677,0,0.441321,0)`), 5264)
	wantNum(t, run(t, in, src, `=AMORDEGRC(9940.54,DATE(2019,3,31),DATE(2020,3,30),4677,1,0.441321,0)`), 0)
	wantNum(t, run(t, in, src, `=AMORDEGRC(100,DATE(1998,2,28),DATE(2000,2,29),10,0,0.3)`), 90)
	wantNum(t, run(t, in, src, `=AMORDEGRC(100,DATE(1998,2,28),DATE(2000,2,29),10,1,0.3)`), 5)
	wantNum(t, run(t, in, src, `=AMORDEGRC(2400,DATE(2020,5,15),DATE(2020,5,15),300,0,0.15,1)`), 900)
	wantNum(t, run(t, in, src, `=AMORDEGRC(2400,DATE(2020,5,15),DATE(2020,5,15),300,1,0.15,1)`), 563)
	wantNum(t, run(t, in, src, `=AMORDEGRC(2400,DATE(2024,2,29),DATE(2024,12,31),300,1,0.15,1)`), 617)
	wantNum(t, run(t, in, src, `=AMORDEGRC(100,DATE(1998,2,28),DATE(1999,2,28),10,0,0.15,0)`), 38)
	wantNum(t, run(t, in, src, `=AMORDEGRC(100,DATE(1998,2,28),DATE(1999,2,28),10,1,0.15,0)`), 23)
	wantNum(t, run(t, in, src, `=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),300,1,0.333333333333333,1)`), 980)
	wantNum(t, run(t, in, src, `=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),300,0,0.15,4)`), 328)
	wantNum(t, run(t, in, src, `=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),300,1,0.15,4)`), 777)

	for _, tc := range []struct {
		rate float64
		want float64
	}{
		{0.3, 902}, {0.25, 776}, {0.24, 949}, {0.2222, 893}, {0.21, 853}, {0.1, 545},
	} {
		f := "=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),300,1," +
			strconv.FormatFloat(tc.rate, 'g', -1, 64) + ",1)"
		wantNum(t, run(t, in, src, f), tc.want)
	}
	wantErr(t, run(t, in, src, `=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),300,1,0.5,1)`), cell.ErrNum)
	if v := run(t, in, src, `=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),300,1,0.49,1)`); v.Type == cell.TypeError {
		t.Fatalf("rate 0.49 should be valid, got %v", v.Err)
	}
	wantNum(t, run(t, in, src, `=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),300,0.5,0.15,1)`), 0)
	wantNum(t, run(t, in, src, `=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),300,1.9,0.15,1)`), 776)
	wantNum(t, run(t, in, src, `=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),300,2.9,0.15,1)`), 485)

	for _, tc := range []struct {
		period int
		want   float64
	}{
		{1, 11738}, {2, 7336}, {3, 4585}, {4, 2866}, {5, 2388}, {6, 2388},
	} {
		f := `=AMORDEGRC(50000,DATE(2003,1,1),DATE(2003,12,31),500,` +
			strconv.Itoa(tc.period) + `,0.15,1)`
		wantNum(t, run(t, in, src, f), tc.want)
	}

	for _, f := range []string{
		`=AMORDEGRC(0,DATE(2008,8,19),DATE(2008,12,31),300,1,0.15)`,
		`=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),-1,1,0.15)`,
		`=AMORDEGRC(100,DATE(2008,8,19),DATE(2008,12,31),200,1,0.15)`,
		`=AMORDEGRC(2400,DATE(2008,12,31),DATE(2008,8,19),300,1,0.15)`,
		`=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),300,-1,0.15)`,
		`=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),300,0,0.15,2)`,
		`=AMORDEGRC(2400,DATE(2008,8,19),DATE(2008,12,31),300,1,0,1)`,
	} {
		wantErr(t, run(t, in, src, f), cell.ErrNum)
	}
}

func TestTextWebAndModernDataFunctions(t *testing.T) {
	in := intern.New()
	str := func(s string) cell.CellValue { return cell.NewString(in.Intern(s)) }
	xmlText := `<books><book id="1"><title>Go</title></book><book id="2"><title>Calc</title></book></books>`
	src := mapSource{
		cell.MakeCoord(0, 0, 0): str(xmlText),
		cell.MakeCoord(0, 0, 1): str(`{"Price": 12.5, "Name": "Widget"}`),
		cell.MakeCoord(0, 0, 2): str("Price"),
		cell.MakeCoord(0, 0, 3): str("Name"),
		// Data for TRIMRANGE in E1:H4 with values at F2 and G3.
		cell.MakeCoord(0, 1, 5): cell.NewNumber(7),
		cell.MakeCoord(0, 2, 6): cell.NewNumber(9),
	}
	wantString(t, in, run(t, in, src, `=ENCODEURL("Hello World/ä")`), "Hello%20World%2F%C3%A4")
	wantString(t, in, run(t, in, src, `=BAHTTEXT(1234.56)`), "หนึ่งพันสองร้อยสามสิบสี่บาทห้าสิบหกสตางค์")
	wantString(t, in, run(t, in, src, `=BAHTTEXT(0)`), "ศูนย์บาทถ้วน")
	wantString(t, in, run(t, in, src, `=BAHTTEXT(21)`), "ยี่สิบเอ็ดบาทถ้วน")
	wantString(t, in, run(t, in, src, `=BAHTTEXT(100)`), "หนึ่งร้อยบาทถ้วน")
	wantString(t, in, run(t, in, src, `=BAHTTEXT(-5.25)`), "ลบห้าบาทยี่สิบห้าสตางค์")
	wantString(t, in, run(t, in, src, `=PHONETIC("abc")`), "abc")
	wantString(t, in, run(t, in, src, `=ASC("ＡＢＣ　１２３")`), "ABC 123")
	wantString(t, in, run(t, in, src, `=DBCS("ABC 123")`), "ＡＢＣ　１２３")
	wantString(t, in, run(t, in, src, `=JIS("ABC 123")`), "ＡＢＣ　１２３")
	wantString(t, in, run(t, in, src, `=LEFTB("abcdef",3)`), "abc")
	wantString(t, in, run(t, in, src, `=RIGHTB("abcdef",2)`), "ef")
	wantString(t, in, run(t, in, src, `=MIDB("abcdef",2,3)`), "bcd")
	wantNum(t, run(t, in, src, `=LENB("abc")`), 3)

	wantString(t, in, run(t, in, src, `=INDEX(FILTERXML(A1,"//book/title"),1,1)`), "Go")
	wantString(t, in, run(t, in, src, `=INDEX(FILTERXML(A1,"//book/title"),2,1)`), "Calc")
	wantString(t, in, run(t, in, src, `=FILTERXML(A1,"//book[@id='2']/title")`), "Calc")
	wantString(t, in, run(t, in, src, `=INDEX(FILTERXML(A1,"//book/@id"),2,1)`), "2")
	wantErr(t, run(t, in, src, `=FILTERXML(A1,"//nope")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=FILTERXML("<a>","//a")`), cell.ErrValue)

	wantNum(t, run(t, in, src, `=EPOCHTODATE(0)-DATE(1970,1,1)`), 0)
	wantNum(t, run(t, in, src, `=EPOCHTODATE(86400)-DATE(1970,1,2)`), 0)
	wantNum(t, run(t, in, src, `=EPOCHTODATE(86400000,2)-DATE(1970,1,2)`), 0)

	wantNum(t, run(t, in, src, `=ROWS(TRIMRANGE(E1:H4))`), 2)
	wantNum(t, run(t, in, src, `=COLUMNS(TRIMRANGE(E1:H4))`), 2)
	wantNum(t, run(t, in, src, `=ROWS(TRIMRANGE(E1:H4,1,0))`), 3)
	wantNum(t, run(t, in, src, `=INDEX(TRIMRANGE(E1:H4),1,1)`), 7)
	wantErr(t, run(t, in, src, `=TRIMRANGE(A10:B12)`), cell.ErrCalc)

	wantNum(t, run(t, in, src, `=FIELDVALUE(B1,C1)`), 12.5)
	wantString(t, in, run(t, in, src, `=FIELDVALUE(B1,D1)`), "Widget")
	wantErr(t, run(t, in, src, `=FIELDVALUE(B1,"Missing")`), cell.ErrField)

	wantErr(t, run(t, in, src, `=WEBSERVICE("https://example.com")`), cell.ErrConnect)
	wantErr(t, run(t, in, src, `=PY(1,2)`), cell.ErrBlocked)
	wantErr(t, run(t, in, src, `=CALL("foo")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=REGISTER.ID("foo")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=CUBEMEMBER("conn","[x]")`), cell.ErrConnect)

	wantApprox(t, run(t, in, src, `=EUROCONVERT(1,"EUR","DEM")`), 1.96, 1e-12)
	wantApprox(t, run(t, in, src, `=EUROCONVERT(1,"EUR","DEM",TRUE)`), 1.95583, 1e-12)
	wantApprox(t, run(t, in, src, `=EUROCONVERT(1,"EUR","FRF")`), 6.56, 1e-12)
	wantErr(t, run(t, in, src, `=EUROCONVERT(1,"XYZ","EUR")`), cell.ErrValue)
}

func TestExoticFunctionExpansion(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantApprox(t, run(t, in, src, `=IMREAL(IMCOSH("i"))`), math.Cos(1), 1e-12)
	wantNum(t, run(t, in, src, `=IMREAL(IMSINH("i"))`), 0)
	wantApprox(t, run(t, in, src, `=IMAGINARY(IMTANH("i"))`), math.Tan(1), 1e-12)
	wantApprox(t, run(t, in, src, `=IMREAL(IMCOT("1"))`), 1/math.Tan(1), 1e-12)
	wantApprox(t, run(t, in, src, `=IMAGINARY(IMCOT("i"))`), -1/math.Tanh(1), 1e-12)
	wantApprox(t, run(t, in, src, `=IMREAL(IMSEC("0"))`), 1, 1e-12)
	wantApprox(t, run(t, in, src, `=IMREAL(IMCSC("1"))`), 1/math.Sin(1), 1e-12)
	wantApprox(t, run(t, in, src, `=IMREAL(IMSECH("0"))`), 1, 1e-12)
	wantNum(t, run(t, in, src, `=IMAGINARY(IMCSCH("1"))`), 0)

	wantApprox(t, run(t, in, src, `=PROB({0,1,2,3},{0.2,0.3,0.1,0.4},2)`), 0.1, 1e-12)
	wantApprox(t, run(t, in, src, `=PROB({0,1,2,3},{0.2,0.3,0.1,0.4},1,3)`), 0.8, 1e-12)
	wantErr(t, run(t, in, src, `=PROB({0,1,2},{0.5,0.5,0.5},1)`), cell.ErrNum)
	wantErr(t, run(t, in, src, `=PROB({0,1,2},{0.5,0,0.5},1)`), cell.ErrNum)
	wantErr(t, run(t, in, src, `=PROB({0,1},{0.5,0.4},1)`), cell.ErrNum)
	wantApprox(t, run(t, in, src, `=PEARSON({1,2,3},{2,4,6})`), 1, 1e-12)
	wantApprox(t, run(t, in, src, `=HYPOT(3,4)`), 5, 1e-12)
	wantApprox(t, run(t, in, src, `=HYPOT(3,4,12)`), 13, 1e-12)

	wantApprox(t, run(t, in, src, `=VDB(2400,300,10,0,1)`), 480, 1e-9)
	wantApprox(t, run(t, in, src, `=VDB(2400,300,10,0,0.875,1.5)`), 315, 1e-9)
	wantApprox(t, run(t, in, src, `=VDB(2400,300,10,1,2)`), 384, 1e-9)
	wantApprox(t, run(t, in, src, `=VDB(2400,300,10,1,2,2,TRUE)`), 384, 1e-9)
	wantErr(t, run(t, in, src, `=VDB(2400,300,10,-1,1)`), cell.ErrNum)
	wantErr(t, run(t, in, src, `=VDB(2400,300,10,5,4)`), cell.ErrNum)
	wantErr(t, run(t, in, src, `=RTD("prog","","topic")`), cell.ErrConnect)
}

func TestFilterXMLXPathExtensions(t *testing.T) {
	in := intern.New()
	xmlText := `<root><item id="1" cat="a"><name>Alpha</name><price>10</price></item>` +
		`<item id="2" cat="b"><name>Beta</name><price>20</price></item>` +
		`<item id="3" cat="a"><name>Gamma</name><price>30</price></item></root>`
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewString(in.Intern(xmlText)),
	}
	wantString(t, in, run(t, in, src, `=FILTERXML(A1,"//item[position()=2]/name")`), "Beta")
	wantString(t, in, run(t, in, src, `=FILTERXML(A1,"//item[last()]/name")`), "Gamma")
	wantString(t, in, run(t, in, src, `=FILTERXML(A1,"//item[price>10 and price<30]/name")`), "Beta")
	wantString(t, in, run(t, in, src, `=FILTERXML(A1,"//item[@cat='a' and @id!='1']/name")`), "Gamma")
	wantString(t, in, run(t, in, src, `=FILTERXML(A1,"//item[not(@cat='a')]/name")`), "Beta")
	wantString(t, in, run(t, in, src, `=FILTERXML(A1,"//item[contains(name,'et')]/name")`), "Beta")
	wantString(t, in, run(t, in, src, `=FILTERXML(A1,"//item[starts-with(name,'Al')]/name")`), "Alpha")
	wantString(t, in, run(t, in, src, `=FILTERXML(A1,"//item[ends-with(name,'ma')]/name")`), "Gamma")
	wantString(t, in, run(t, in, src, `=FILTERXML(A1,"//item[normalize-space(name)='Beta']/price")`), "20")
	wantString(t, in, run(t, in, src, `=INDEX(FILTERXML(A1,"//item/name/text()"),1,1)`), "Alpha")
	wantString(t, in, run(t, in, src, `=INDEX(FILTERXML(A1,"//item[@cat='b' or @id='1']/name"),2,1)`), "Beta")
	wantString(t, in, run(t, in, src, `=INDEX(FILTERXML(A1,"//item[@cat='a']/@id"),2,1)`), "3")
}

func TestDBCSByteVariants(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	runLocale := func(loc format.InputLocale, f string) cell.CellValue {
		t.Helper()
		n, err := Parse(f, 0)
		if err != nil {
			t.Fatalf("Parse(%q): %v", f, err)
		}
		p, err := Compile(n)
		if err != nil {
			t.Fatalf("Compile(%q): %v", f, err)
		}
		vm := NewVM(in, src)
		vm.SetInputLocale(loc)
		v, err := vm.Run(p)
		if err != nil {
			t.Fatalf("Run(%q): %v", f, err)
		}
		return v
	}
	ja := format.InputLocale{CaseLocale: "ja-JP"}
	wantNum(t, runLocale(ja, `=LENB("あいう")`), 6)
	wantNum(t, runLocale(ja, `=LENB("Aあｱ")`), 4)
	wantString(t, in, runLocale(ja, `=LEFTB("あいう",4)`), "あい")
	wantString(t, in, runLocale(ja, `=RIGHTB("あいう",4)`), "いう")
	wantString(t, in, runLocale(ja, `=MIDB("あいうえお",3,4)`), "いう")
	wantString(t, in, runLocale(ja, `=REPLACEB("あいう",3,2,"X")`), "あXう")
	wantNum(t, runLocale(ja, `=FINDB("う","あいう")`), 5)
	wantNum(t, runLocale(ja, `=SEARCHB("?う","あいう")`), 3)
	wantNum(t, runLocale(format.InputEN, `=LENB("あいう")`), 3)
}

type boundaryResolver struct {
	calls []string
}

func (r *boundaryResolver) ResolveExternal(fn string, args []string) (ExternalResult, error) {
	r.calls = append(r.calls, fn)
	switch fn {
	case "CALL":
		return ExternalResult{Value: SpecNumber(7)}, nil
	case "REGISTER.ID":
		return ExternalResult{Value: SpecString("rid")}, nil
	case "REGISTER":
		return ExternalResult{Value: SpecString("ok")}, nil
	case "WEBSERVICE":
		return ExternalResult{Value: SpecString("body")}, nil
	case "STOCKHISTORY":
		return ExternalResult{Rows: [][]ValueSpec{{SpecString("2020-01-01"), SpecNumber(1)}}}, nil
	case "PY":
		return ExternalResult{Value: SpecNumber(42)}, nil
	case "CUBEMEMBER":
		return ExternalResult{Value: SpecString("[m]")}, nil
	case "CUBEKPIMEMBER":
		return ExternalResult{Value: SpecString("kpi")}, nil
	case "CUBEMEMBERPROPERTY":
		return ExternalResult{Value: SpecString("prop")}, nil
	case "CUBERANKEDMEMBER":
		return ExternalResult{Value: SpecString("ranked")}, nil
	case "CUBESET":
		return ExternalResult{Value: SpecString("set")}, nil
	case "CUBESETCOUNT":
		return ExternalResult{Value: SpecNumber(3)}, nil
	case "CUBEVALUE":
		return ExternalResult{Value: SpecNumber(123)}, nil
	case "RTD":
		return ExternalResult{Value: SpecString("tick")}, nil
	}
	return ExternalResult{Value: SpecString(fn)}, nil
}

func (r *boundaryResolver) ResolvePhonetic(text string) (string, bool) {
	return "reading:" + text, true
}

type fixedPhoneticResolver struct{}

func (fixedPhoneticResolver) ResolvePhonetic(text string) (string, bool) {
	return "kana:" + text, true
}

func TestResolverHooksForCALLPhoneticAndExternalData(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	runVM := func(vm *VM, f string) cell.CellValue {
		t.Helper()
		n, err := Parse(f, 0)
		if err != nil {
			t.Fatalf("Parse(%q): %v", f, err)
		}
		p, err := Compile(n)
		if err != nil {
			t.Fatalf("Compile(%q): %v", f, err)
		}
		v, err := vm.Run(p)
		if err != nil {
			t.Fatalf("Run(%q): %v", f, err)
		}
		return v
	}
	res := &boundaryResolver{}
	vm := NewVM(in, src)
	vm.SetExternalResolver(res)
	wantNum(t, runVM(vm, `=CALL("KERNEL32","GetTickCount")`), 7)
	wantString(t, in, runVM(vm, `=REGISTER.ID("x")`), "rid")
	wantString(t, in, runVM(vm, `=REGISTER("x")`), "ok")
	wantString(t, in, runVM(vm, `=WEBSERVICE("https://example.com")`), "body")
	wantNum(t, runVM(vm, `=INDEX(STOCKHISTORY("AAPL",DATE(2020,1,1)),1,2)`), 1)
	wantNum(t, runVM(vm, `=PY(1,2)`), 42)
	wantString(t, in, runVM(vm, `=CUBEMEMBER("conn","[m]")`), "[m]")
	wantString(t, in, runVM(vm, `=CUBEKPIMEMBER("conn","[Measures].[Sales]","Sales")`), "kpi")
	wantString(t, in, runVM(vm, `=CUBEMEMBERPROPERTY("conn","[Product].[All]","Color")`), "prop")
	wantString(t, in, runVM(vm, `=CUBERANKEDMEMBER("conn","[Product].[All]",1)`), "ranked")
	wantString(t, in, runVM(vm, `=CUBESET("conn","[Product].[All]","Top Products")`), "set")
	wantNum(t, runVM(vm, `=CUBESETCOUNT("[set]")`), 3)
	wantNum(t, runVM(vm, `=CUBEVALUE("conn","[Measures].[Sales]")`), 123)
	wantString(t, in, runVM(vm, `=RTD("prog","","topic")`), "tick")
	wantString(t, in, runVM(vm, `=PHONETIC("東京")`), "reading:東京")

	vm2 := NewVM(in, src)
	vm2.SetPhoneticResolver(fixedPhoneticResolver{})
	wantString(t, in, runVM(vm2, `=PHONETIC("漢字")`), "kana:漢字")
	if len(res.calls) < 5 {
		t.Fatalf("resolver calls = %v", res.calls)
	}
}

func TestFormulaBreadthResourceCaps(t *testing.T) {
	in := intern.New()
	str := func(v string) cell.CellValue { return cell.NewString(in.Intern(v)) }
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(3), cell.MakeCoord(0, 0, 1): cell.NewNumber(10),
		cell.MakeCoord(0, 0, 2): cell.NewNumber(5),
		cell.MakeCoord(0, 1, 0): str(strings.Repeat("a", maxFilterXMLBytes+1)),
		cell.MakeCoord(0, 2, 0): str(strings.Repeat("<a>", maxFilterXMLDepth+1) + strings.Repeat("</a>", maxFilterXMLDepth+1)),
		cell.MakeCoord(0, 3, 0): str("<r>" + strings.Repeat("<a/>", maxFilterXMLNodes) + "</r>"),
		cell.MakeCoord(0, 4, 0): str("/" + strings.Repeat("a", maxFilterXMLXPathBytes+1)),
		cell.MakeCoord(0, 5, 0): str("1." + strings.Repeat("0", maxComplexTextLen) + "+2i"),
	}
	wantErr(t, run(t, in, src, `=FILTERXML(A2,"//a")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=FILTERXML(A3,"//a")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=FILTERXML(A4,"//a")`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=FILTERXML("<a><b>1</b></a>",A5)`), cell.ErrValue)
	wantErr(t, run(t, in, src, `=IMREAL(A6)`), cell.ErrNum)

	// Cumulative distributions now use closed-form paths instead of looping
	// to k, so very large parameters complete quickly and accurately.
	wantApprox(t, run(t, in, src, `=BINOM.DIST(3,10,0.5,TRUE)`), 0.171875, 1e-12)
	wantApprox(t, run(t, in, src, `=POISSON.DIST(2,5,TRUE)`), 0.12465201948308108, 1e-12)
	inv := run(t, in, src, `=BINOM.INV(1000000000,0.5,0.5)`)
	if inv.Err != cell.ErrNone {
		t.Fatalf("large BINOM.INV error = %v", inv.Err)
	}
	if inv.Num < 499999990 || inv.Num > 500000010 {
		t.Fatalf("large BINOM.INV = %v", inv.Num)
	}
	wantErr(t, run(t, in, src, `=HYPGEOM.DIST(1500000,3000000,3000000,6000000,TRUE)`), cell.ErrNum)
}

// Excel's FREQUENCY ignores error values in the bins array (they are dropped)
// while errors in the data array propagate.
func TestFrequencyErrorBinsAndData(t *testing.T) {
	in := intern.New()
	src := mapSource{
		cell.MakeCoord(0, 0, 0): cell.NewNumber(0.5),
		cell.MakeCoord(0, 1, 0): cell.NewNumber(1.5),
		cell.MakeCoord(0, 2, 0): cell.NewError(cell.ErrDiv0),
		cell.MakeCoord(0, 0, 1): cell.NewNumber(1),
		cell.MakeCoord(0, 1, 1): cell.NewError(cell.ErrDiv0),
		cell.MakeCoord(0, 2, 1): cell.NewNumber(3),
	}
	freq := evalArray(t, in, src, `=FREQUENCY(A1:A2,B1:B3)`)
	if len(freq.Data) != 3 || freq.Data[0].Num != 1 || freq.Data[1].Num != 1 || freq.Data[2].Num != 0 {
		t.Fatalf("FREQUENCY with error bin = %+v", freq.Data)
	}
	wantNum(t, run(t, in, src, `=INDEX(FREQUENCY(A1:A2,B1:B3),2)`), 1)
	wantErr(t, run(t, in, src, `=INDEX(FREQUENCY(A1:A3,B1:B1),1)`), cell.ErrDiv0)
}

// AGGREGATE functions 14..19 accept an array k and return an array result.
func TestAggregateArrayK(t *testing.T) {
	in := intern.New()
	src := mapSource{}
	wantNum(t, run(t, in, src, `=SUM(AGGREGATE(14,6,{1,2,3},{1,2})*{10,1})`), 32)
	wantNum(t, run(t, in, src, `=SUM(AGGREGATE(15,6,{1,2,3},{1,2})*{10,1})`), 12)
	wantNum(t, run(t, in, src, `=INDEX(AGGREGATE(14,6,{1,2,3},{1,2}),2)`), 2)
}

// An OFFSET area grid as SUMIF's sum range lifts into one SUMIF per area.
func TestSumIfOffsetAreaGrid(t *testing.T) {
	in := intern.New()
	str := func(s string) cell.CellValue { return cell.NewString(in.Intern(s)) }
	src := mapSource{
		cell.MakeCoord(0, 0, 0): str("x"),           // A1
		cell.MakeCoord(0, 1, 0): str("y"),           // A2
		cell.MakeCoord(0, 2, 0): str("x"),           // A3
		cell.MakeCoord(0, 0, 1): cell.NewNumber(1),  // B1
		cell.MakeCoord(0, 1, 1): cell.NewNumber(2),  // B2
		cell.MakeCoord(0, 2, 1): cell.NewNumber(3),  // B3
		cell.MakeCoord(0, 0, 2): cell.NewNumber(10), // C1
		cell.MakeCoord(0, 1, 2): cell.NewNumber(20), // C2
		cell.MakeCoord(0, 2, 2): cell.NewNumber(30), // C3
	}
	wantNum(t, run(t, in, src, `=SUMIF(A1:A3,"x",OFFSET(A1:A3,,1))`), 4)
	wantNum(t, run(t, in, src, `=SUM(SUMIF(A1:A3,"x",OFFSET(A1:A3,,{1,2})))`), 44)
}
