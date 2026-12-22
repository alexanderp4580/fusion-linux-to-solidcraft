import adsk.core
import adsk.fusion
import json
import os
import struct
import traceback

DESIGNS = []
OUT_DIR = ""


def placed_components(design):
    yield design.rootComponent, None
    for occurrence in design.rootComponent.allOccurrences:
        yield occurrence.component, occurrence


def write_stl(mesh_body, occurrence, path):
    mesh = mesh_body.displayMesh
    coordinates = mesh.nodeCoordinatesAsDouble
    indices = mesh.nodeIndices
    matrix = occurrence.transform2.asArray() if occurrence else (1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1)

    def placed(node):
        x, y, z = coordinates[3 * node], coordinates[3 * node + 1], coordinates[3 * node + 2]
        return [10 * (matrix[4 * r] * x + matrix[4 * r + 1] * y + matrix[4 * r + 2] * z + matrix[4 * r + 3]) for r in range(3)]

    triangles = len(indices) // 3
    with open(path, "wb") as handle:
        handle.write(b"Fusion mesh body, mm".ljust(80, b" "))
        handle.write(struct.pack("<I", triangles))
        for t in range(triangles):
            corners = [value for k in range(3) for value in placed(indices[3 * t + k])]
            handle.write(struct.pack("<12fH", 0.0, 0.0, 0.0, *corners, 0))
    return triangles


def reveal(design):
    for component, occurrence in placed_components(design):
        if occurrence:
            occurrence.isLightBulbOn = True
        component.isBodiesFolderLightBulbOn = True
        for body in component.bRepBodies:
            body.isLightBulbOn = True


def inspect(design, folder):
    report = {"bodies": [], "meshes": [], "sketches": [], "errors": []}
    for component, occurrence in placed_components(design):
        for body in component.bRepBodies:
            report["bodies"].append({"component": component.name, "name": body.name, "solid": body.isSolid,
                                     "visible": body.isVisible, "volume_mm3": round(body.volume * 1000, 3),
                                     "area_mm2": round(body.area * 100, 3)})
        for mesh_body in component.meshBodies:
            path = os.path.join(folder, "mesh-{}.stl".format(len(report["meshes"]) + 1))
            entry = {"component": component.name, "name": mesh_body.name}
            try:
                entry["triangles"] = write_stl(mesh_body, occurrence, path)
                entry["file"] = os.path.basename(path)
            except Exception:
                entry["error"] = traceback.format_exc()[-400:]
            report["meshes"].append(entry)
        for sketch in component.sketches:
            report["sketches"].append({"component": component.name, "name": sketch.name, "curves": sketch.sketchCurves.count,
                                       "points": sketch.sketchPoints.count})
    if report["bodies"]:
        try:
            reveal(design)
            path = os.path.join(folder, "all-bodies.step")
            manager = design.exportManager
            if manager.execute(manager.createSTEPExportOptions(path, design.rootComponent)):
                report["step"] = "all-bodies.step"
        except Exception:
            report["errors"].append(traceback.format_exc()[-400:])
    return report


def run(context):
    app = adsk.core.Application.get()
    ui = app.userInterface
    done = 0
    for design_id, stem in DESIGNS:
        folder = OUT_DIR + "/" + stem
        os.makedirs(folder, exist_ok=True)
        report = {"id": design_id, "design": stem}
        try:
            document = app.documents.open(app.data.findFileById(design_id))
            try:
                design = adsk.fusion.Design.cast(document.products.itemByProductType("DesignProductType"))
                report.update(inspect(design, folder))
                done += 1
            finally:
                document.close(False)
        except Exception:
            report["errors"] = [traceback.format_exc()[-600:]]
        with open(folder + "/report.json", "w") as handle:
            json.dump(report, handle, indent=1)
    ui.messageBox("Leftovers read {} of {} designs".format(done, len(DESIGNS)))
