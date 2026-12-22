package timeline

import "testing"

func lostSketchHole(faces []FaceRecord) Step {
	return Step{Name: "Hole1", Faces: faces, Raw: []byte(`{"x":{"props":{"position":{"mm":[10,5,34.5]},"direction":{"v":[0,0,-1]}}}}`)}
}

func cylinder(x, y float64) FaceRecord {
	return FaceRecord{Surface: SurfaceRecord{Type: "Cylinder", Origin: [3]float64{x, y, 32}, Axis: [3]float64{0, 0, -1}}}
}

func TestHolesWhoseSketchWasDeletedAreReadFromTheirFaces(t *testing.T) {
	hole, err := lostSketchHole([]FaceRecord{cylinder(10, 5), cylinder(50, 5)}).Hole()
	if err != nil {
		t.Fatal(err)
	}

	got := hole.Positions()
	if len(got) != 2 || got[1] != [3]float64{50, 5, 34.5} {
		t.Fatalf("positions = %v", got)
	}
}

func TestCylindersThatMissTheRecordedPositionAreIgnored(t *testing.T) {
	hole, err := lostSketchHole([]FaceRecord{cylinder(50, 5)}).Hole()
	if err != nil {
		t.Fatal(err)
	}

	if got := hole.Positions(); len(got) != 1 || got[0] != [3]float64{10, 5, 34.5} {
		t.Fatalf("positions = %v", got)
	}
}
