"""Convert the licensed Ally FBX to the compact ID7M browser mesh.
Usage: blender -b -t 2 --python tools/export_ally.py -- input.fbx texture.png frontend/assets
"""
import bpy, sys, math, gzip, struct
from pathlib import Path
from mathutils import Vector

SHAPES = ('AA','EE','IH','OH','OU','pp','EyeBlink_L','EyeBlink_R','smile')

def convert_vector(v):
    return Vector((v.x, v.z, -v.y))

def quantize(values, factor):
    return struct.pack('<' + 'h'*len(values), *(max(-32768,min(32767,round(x*factor))) for x in values))

def main():
    fbx, texture, output = sys.argv[sys.argv.index('--')+1:]
    out = Path(output)
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.ops.import_scene.fbx(filepath=str(Path(fbx).resolve()))
    obj = next(o for o in bpy.context.scene.objects if o.type == 'MESH')
    mesh = obj.data
    keys = mesh.shape_keys.key_blocks
    for key in keys:
        key.value=0
    world = obj.matrix_world
    basis = [convert_vector(world @ v.co) for v in keys[0].data]
    low = Vector(tuple(min(v[i] for v in basis) for i in range(3)))
    high = Vector(tuple(max(v[i] for v in basis) for i in range(3)))
    center = (low+high)/2
    scale = 2.3/(high.y-low.y)
    normal_matrix = world.to_3x3().inverted().transposed()
    mesh.calc_loop_triangles()
    uv = mesh.uv_layers.active.data
    lookup, vertices, indices, originals = {}, [], [], []
    for tri in mesh.loop_triangles:
        for loop in tri.loops:
            idx = mesh.loops[loop].vertex_index
            u,v = uv[loop].uv
            k = (idx,round(u,6),round(v,6))
            if k not in lookup:
                lookup[k] = len(vertices)
                n = convert_vector(normal_matrix @ mesh.vertices[idx].normal).normalized()
                vertices.append(tuple((basis[idx]-center)*scale)+tuple(n)+(u,v))
                originals.append(idx)
            indices.append(lookup[k])
    assert len(vertices)<65536
    data = bytearray(struct.pack('<4sIII',b'ALLY',len(vertices),len(indices),len(SHAPES)))
    for vertex in vertices:
        data.extend(quantize(vertex,4096))
    for shape in SHAPES:
        for idx in originals:
            delta = convert_vector(world.to_3x3() @ (keys[shape].data[idx].co-keys[0].data[idx].co))*scale
            data.extend(quantize(delta,16384))
    data.extend(struct.pack('<'+'H'*len(indices),*indices))
    out.mkdir(parents=True,exist_ok=True)
    (out/'ally-head.bin.gz').write_bytes(gzip.compress(data,mtime=0))
    print('EXPORTED',len(vertices),len(indices),len(data))

    # Neutral preview with the original baked color and alpha.
    material = bpy.data.materials.new('Ally preview')
    material.use_nodes=True
    nodes=material.node_tree.nodes; links=material.node_tree.links
    nodes.clear()
    tex=nodes.new('ShaderNodeTexImage'); tex.image=bpy.data.images.load(str(Path(texture).resolve()))
    emit=nodes.new('ShaderNodeEmission'); links.new(tex.outputs['Color'],emit.inputs['Color'])
    transparent=nodes.new('ShaderNodeBsdfTransparent')
    mix=nodes.new('ShaderNodeMixShader'); links.new(tex.outputs['Alpha'],mix.inputs[0]); links.new(transparent.outputs[0],mix.inputs[1]); links.new(emit.outputs[0],mix.inputs[2])
    dest=nodes.new('ShaderNodeOutputMaterial'); links.new(mix.outputs[0],dest.inputs['Surface'])
    obj.data.materials.clear(); obj.data.materials.append(material)
    scene=bpy.context.scene
    target=Vector((center.x,-center.z,center.y))
    bpy.ops.object.camera_add(location=target+Vector((0,-1,0)))
    cam=bpy.context.object; cam.rotation_euler=(target-cam.location).to_track_quat('-Z','Y').to_euler()
    cam.data.type='ORTHO';cam.data.ortho_scale=(high.y-low.y)*1.14;scene.camera=cam
    scene.render.engine='CYCLES';scene.cycles.samples=12;scene.cycles.use_denoising=False
    scene.render.resolution_x=600;scene.render.resolution_y=600;scene.render.resolution_percentage=100
    scene.render.film_transparent=True;scene.view_settings.view_transform='Standard'
    scene.render.image_settings.file_format='PNG';scene.render.image_settings.color_mode='RGBA'
    scene.render.filepath=str((out/'ally-preview.png').resolve())
    bpy.ops.render.render(write_still=True)

if __name__=='__main__':
    main()
