package formula

import (
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/intern"
)

func TestProbabilityDistributions(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	// Normal.
	wantApprox(t, run(t, in, src, "=NORM.S.DIST(0,TRUE)"), 0.5, 1e-14)
	wantApprox(t, run(t, in, src, "=NORM.S.DIST(0,FALSE)"), 0.3989422804014327, 1e-14)
	wantApprox(t, run(t, in, src, "=NORM.S.DIST(0,0)"), 0.3989422804014327, 1e-14)
	wantApprox(t, run(t, in, src, "=NORM.DIST(42,40,1.5,TRUE)"), 0.9087887802741321, 1e-12)
	wantApprox(t, run(t, in, src, "=NORM.DIST(42,40,1.5,FALSE)"), 0.10934004978399577, 1e-12)
	wantApprox(t, run(t, in, src, "=NORM.S.INV(0.975)"), 1.959963984540054, 1e-12)
	wantApprox(t, run(t, in, src, "=NORM.S.INV(0.5)"), 0, 1e-14)
	wantApprox(t, run(t, in, src, "=NORM.INV(0.9,10,2)"), 12.5631031310892, 1e-11)
	wantErr(t, run(t, in, src, "=NORM.DIST(1,0,0,TRUE)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=NORM.INV(0,0,1)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=NORM.INV(1,0,1)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=NORM.INV(0.5,0,0)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=NORM.S.INV(1.5)"), cell.ErrNum)

	// Student's t.
	wantApprox(t, run(t, in, src, "=T.DIST(0,5,TRUE)"), 0.5, 1e-14)
	wantApprox(t, run(t, in, src, "=T.DIST(2.2281388519862606,10,TRUE)"), 0.975, 1e-12)
	wantApprox(t, run(t, in, src, "=T.DIST(-2.2281388519862606,10,TRUE)"), 0.025, 1e-12)
	wantApprox(t, run(t, in, src, "=T.DIST(2,10,FALSE)"), 0.06114576632121823, 1e-12)
	wantApprox(t, run(t, in, src, "=T.DIST(0,1.5,FALSE)"), 0.3183098861837907, 1e-12)
	wantApprox(t, run(t, in, src, "=T.INV(0.975,10)"), 2.2281388519862606, 1e-12)
	wantApprox(t, run(t, in, src, "=T.INV(0.025,10)"), -2.2281388519862606, 1e-12)
	wantApprox(t, run(t, in, src, "=T.INV(0.5,5)"), 0, 1e-14)
	wantApprox(t, run(t, in, src, "=T.DIST(1.959963984540054,1000000,TRUE)"), 0.975, 1e-6)
	wantErr(t, run(t, in, src, "=T.DIST(0,0.9,TRUE)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=T.DIST(0,0.9,FALSE)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=T.INV(0,5)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=T.INV(1,5)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=T.INV(0.5,0.9)"), cell.ErrNum)

	// Chi-square.
	wantApprox(t, run(t, in, src, "=CHISQ.DIST(3.841458820694124,1,TRUE)"), 0.95, 1e-12)
	wantApprox(t, run(t, in, src, "=CHISQ.DIST(2,2,TRUE)"), 0.6321205588285577, 1e-12)
	wantApprox(t, run(t, in, src, "=CHISQ.DIST(4,4,FALSE)"), 0.1353352832366127, 1e-12)
	wantApprox(t, run(t, in, src, "=CHISQ.DIST(0,1,TRUE)"), 0, 1e-14)
	wantErr(t, run(t, in, src, "=CHISQ.DIST(0,1,FALSE)"), cell.ErrNum)
	wantApprox(t, run(t, in, src, "=CHISQ.DIST(0,2,FALSE)"), 0.5, 1e-14)
	wantApprox(t, run(t, in, src, "=CHISQ.DIST(0,3,FALSE)"), 0, 1e-14)
	wantErr(t, run(t, in, src, "=CHISQ.DIST(-1,1,TRUE)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=CHISQ.DIST(1,0,TRUE)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=CHISQ.DIST(1,1e11,TRUE)"), cell.ErrNum)

	// F.
	wantApprox(t, run(t, in, src, "=F.DIST(1,1,1,TRUE)"), 0.5, 1e-12)
	wantApprox(t, run(t, in, src, "=F.DIST(3,2,4,TRUE)"), 0.84, 1e-12)
	wantApprox(t, run(t, in, src, "=F.DIST(2,2,4,FALSE)"), 0.125, 1e-12)
	wantApprox(t, run(t, in, src, "=F.DIST(0,2,4,FALSE)"), 1, 1e-14)
	wantApprox(t, run(t, in, src, "=F.DIST(0,3,4,FALSE)"), 0, 1e-14)
	wantErr(t, run(t, in, src, "=F.DIST(0,1,4,FALSE)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=F.DIST(-1,1,1,TRUE)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=F.DIST(1,0,1,TRUE)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=F.DIST(1,1,0,TRUE)"), cell.ErrNum)
}

func TestDepreciationFunctions(t *testing.T) {
	in := intern.New()
	src := mapSource{}

	wantApprox(t, run(t, in, src, "=DB(1000000,100000,6,1,7)"), 186083.33333333334, 1e-6)
	wantApprox(t, run(t, in, src, "=DB(1000000,100000,6,2,7)"), 259639.41666666666, 1e-6)
	wantApprox(t, run(t, in, src, "=DB(1000000,100000,6,7,7)"), 15845.098473848071, 1e-6)
	wantApprox(t, run(t, in, src, "=DB(1000,100,5,1)"), 369, 1e-12)
	wantErr(t, run(t, in, src, "=DB(1000,100,5,1,13)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=DB(1000,100,5,7,7)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=DB(1000,100,0,1)"), cell.ErrNum)

	wantApprox(t, run(t, in, src, "=DDB(2400,300,10,1,2)"), 480, 1e-12)
	wantApprox(t, run(t, in, src, "=DDB(2400,300,10,1)"), 480, 1e-12)
	wantApprox(t, run(t, in, src, "=DDB(2400,300,10,2,2)"), 384, 1e-12)
	wantApprox(t, run(t, in, src, "=DDB(2400,300,10,10,2)"), 22.122547200000042, 1e-9)
	wantApprox(t, run(t, in, src, "=DDB(2400,300,10,3,1.5)"), 260.1, 1e-9)
	wantErr(t, run(t, in, src, "=DDB(2400,300,10,11)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=DDB(2400,300,10,0)"), cell.ErrNum)
	wantErr(t, run(t, in, src, "=DDB(2400,300,10,1,0)"), cell.ErrNum)
}
