"""Generate the original ID7M stylized digital-human bust as a compact WebGL mesh.
Run with Blender: blender -b -t 2 --python tools/build-avatar.py
No external models or textures.
"""
import bpy, math, gzip, struct, os
from mathutils import Vector
from pathlib import Path
from math import sin, cos, pi, exp

bpy.ops.object.select_all(action='SELECT')
bpy.ops.object.delete(use_global=False)
meshes=[]
def material(name, rgb, rough=.5, metal=0):
    m=bpy.data.materials.new(name); m.diffuse_color=(*rgb,1)
    m.use_nodes=True
    bs=m.node_tree.nodes.get('Principled BSDF')
    bs.inputs['Base Color'].default_value=(*rgb,1); bs.inputs['Roughness'].default_value=rough
    bs.inputs['Metallic'].default_value=metal
    return m

skin=material('Warm ceramic skin',(.61,.31,.22),.62)
skinLight=material('Eyelid',(.55,.255,.19),.64)
lip=material('Rose lip',(.44,.105,.13),.43)
lip2=material('Soft rose lip',(.59,.17,.17),.48)
mouth=material('Mouth interior',(.04,.009,.015))
tooth=material('Teeth',(.88,.83,.76))
white=material('Ivory sclera',(.78,.79,.76),.25)
iris=material('Teal iris',(.09,.36,.39),.3)
irisEdge=material('Dark iris rim',(.012,.07,.09),.35)
pupil=material('Pupil',(.007,.009,.018),.2)
catch=material('Eye highlight',(.9,.97,1),.2)
hair=material('Blue black hair',(.021,.028,.055),.40)
hairShine=material('Hair strands',(.047,.061,.103),.39)
brow=material('Brows',(.062,.028,.032),.5)
jacket=material('Midnight technical fabric',(.035,.058,.094),.49)
collar=material('Graphite collar',(.018,.029,.05),.43)
cyan=material('Cyan trim',(.047,.65,.74),.3)
silver=material('Ear jewelry',(.27,.45,.54),.3,.5)

def finish(obj,mat,group='head'):
    obj.data.materials.append(mat)
    for p in obj.data.polygons:p.use_smooth=True
    meshes.append((obj,mat,group))
    return obj

def ell(name,loc,scale,mat,group='head',rot=None):
    bpy.ops.mesh.primitive_uv_sphere_add(segments=32,ring_count=20,location=loc)
    o=bpy.context.object;o.name=name;o.scale=scale
    if rot:o.rotation_euler=rot
    return finish(o,mat,group)

def surface(name, verts, faces, mat, group='head'):
    mesh=bpy.data.meshes.new(name);mesh.from_pydata(verts,[],faces);mesh.update()
    obj=bpy.data.objects.new(name,mesh);bpy.context.collection.objects.link(obj)
    return finish(obj,mat,group)

def tube(name, points, radii, mat,group='head'):
    # Smooth tube with varying radii, exported as ordinary mesh.
    curve=bpy.data.curves.new(name,'CURVE');curve.dimensions='3D';curve.resolution_u=12
    curve.bevel_depth=1;curve.bevel_resolution=3;curve.use_fill_caps=True
    spline=curve.splines.new('BEZIER');spline.bezier_points.add(len(points)-1)
    for p,co,r in zip(spline.bezier_points,points,radii):
        p.co=co;p.radius=r;p.handle_left_type=p.handle_right_type='AUTO'
    o=bpy.data.objects.new(name,curve);bpy.context.collection.objects.link(o)
    bpy.context.view_layer.objects.active=o;o.select_set(True)
    bpy.ops.object.convert(target='MESH');o.select_set(False)
    return finish(o,mat,group)

def interpolate(z, profile, idx):
    for a,b in zip(profile,profile[1:]):
        if z<=b[0]:
            t=(z-a[0])/(b[0]-a[0]);return a[idx]*(1-t)+b[idx]*t
    return profile[-1][idx]

# The facial surface is continuous; cheeks, brow, eyes and nose are part of the mesh.
profile=[(.98,.06,.11), (1.05,.22,.24),(1.16,.33,.32),(1.33,.43,.39),(1.48,.51,.44),
         (1.64,.55,.46),(1.80,.55,.46),(1.96,.53,.46),(2.12,.52,.46),
         (2.28,.43,.39),(2.43,.23,.24),(2.49,.025,.04)]
def face_depth(x,z,theta,depth):
    front=max(0,cos(theta))
    y=-depth*cos(theta)
    # Smooth sculpted nose, cheeks, orbital sockets, and philtrum.
    def g(cx,cz,sx,sz):return exp(-((x-cx)/sx)**2-((z-cz)/sz)**2)
    relief=(.092*g(0,1.72,.105,.28)+.205*g(0,1.49,.10,.075)+.055*g(0,1.43,.14,.055)
        +.040*g(.31,1.48,.15,.17)+.040*g(-.31,1.48,.15,.17)
        -.047*g(.23,1.78,.13,.08)-.047*g(-.23,1.78,.13,.08)
        +.018*g(0,1.29,.16,.12))
    return y-relief*front**2
vs=[];fs=[];N=96;R=88
for j in range(R):
    z=.98+(2.49-.98)*j/(R-1);width=interpolate(z,profile,1);depth=interpolate(z,profile,2)
    for i in range(N):
        t=2*pi*i/N;x=width*sin(t);vs.append((x,face_depth(x,z,t,depth),z))
for j in range(R-1):
    for i in range(N):
        a=j*N+i;b=j*N+(i+1)%N;fs.append((a,b,b+N,a+N))
fs += [tuple(range(N-1,-1,-1)),tuple((R-1)*N+i for i in range(N))]
surface('Face sculpt',vs,fs,skin)

# Neck and clothing; deliberately independent from the head for smooth rotation.
ell('Neck',(0,.018,.81),(.24,.24,.39),skin,'body')
ell('Shoulder silhouette',(0,.09,.12),(1.01,.43,.48),jacket,'body')
ell('Upper chest',(0,.015,.33),(.64,.37,.50),jacket,'body')
ell('High fitted collar',(0,.02,.62),(.31,.28,.23),collar,'body')
tube('Left seam',[(-.99,-.064,.13),(-.64,-.28,.35),(-.30,-.24,.62)],[.010,.013,.010],cyan,'body')
tube('Right seam',[(.99,-.064,.13),(.64,-.28,.35),(.30,-.24,.62)],[.010,.013,.010],cyan,'body')
tube('Front zip',[(0,-.36,-.14),(0,-.39,.20),(0,-.34,.44),(0,-.28,.66)],[.009,.009,.009,.009],silver,'body')
for side in (-1,1):
    ell('Ear',(.535*side,.025,1.67),(.105,.12,.185),skin)
    ell('Ear inset',(.586*side,-.067,1.68),(.042,.038,.09),skinLight)
    ell('Earring',(.57*side,-.082,1.515),(.035,.022,.035),cyan)
    # Almond opening: tapered custom surface, convex across front.
    cx=side*.221;cz=1.765
    eyeGroup='eyeL' if side<0 else 'eyeR'
    ev=[];ef=[];rows=15;cols=33
    for j in range(rows):
        v=-1+2*j/(rows-1)
        for i in range(cols):
            u=-1+2*i/(cols-1)
            shape=max(0,1-u*u)**.62
            ev.append((cx+.151*u, -.449-.085*max(0,1-u*u-v*v*.75),cz+.047*v*shape+side*.014*u))
    for j in range(rows-1):
        for i in range(cols-1):
            a=j*cols+i;ef.append((a,a+1,a+1+cols,a+cols))
    surface('Almond eye',ev,ef,white,eyeGroup)
    ell('Iris rim',(cx,-.539,cz),(.046,.012,.046),irisEdge,eyeGroup)
    ell('Iris',(cx,-.548,cz),(.038,.010,.038),iris,eyeGroup)
    ell('Pupil',(cx,-.558,cz),(.017,.006,.018),pupil,eyeGroup)
    ell('Eye glint',(cx-.013,-.564,cz+.019),(.010,.003,.009),catch,eyeGroup)
    # Outer lids / eyeliner and brows.
    pointsTop=[];pointsBottom=[]
    for i in range(9):
        u=-1+2*i/8;shape=max(0,1-u*u)**.62
        x=cx+.151*u;z=cz+side*.014*u
        pointsTop.append((x,-.45-.047*shape,z+.047*shape))
        pointsBottom.append((x,-.446-.045*shape,z-.047*shape))
    tube('Upper lash',pointsTop,[.004,.009,.012,.012,.012,.012,.010,.006,.003],brow,eyeGroup)
    tube('Lower lid',pointsBottom,[.004,.006,.008,.009,.009,.008,.006,.004,.002],skinLight,eyeGroup)
    tube('Sculpted eyebrow',[(cx-.16,-.452,1.899),(cx-.07,-.494,1.935),(cx+.04,-.498,1.952),(cx+.15,-.45,1.926)],[.007,.020,.018,.003],brow)
    # nostril shading rather than separate nose sphere.
    ell('Nostril',(side*.077,-.573,1.423),(.022,.010,.012),skinLight)

# Mouth opening and independently deformable upper/lower lip strips.
ell('Mouth cavity',(0,-.408,1.285),(.166,.034,.033),mouth,'mouth')
ell('Teeth',(0,-.437,1.297),(.116,.006,.012),tooth,'teeth')
for upper in (True,False):
    vs=[];fs=[];C=37;RR=7
    for j in range(RR):
        v=j/(RR-1)
        for i in range(C):
            u=-1+2*i/(C-1);shape=max(0,1-u*u)**.62
            seal=1.287+.010*u*u
            cupid=.012*exp(-((abs(u)-.30)/.17)**2)
            height=(.035+cupid) if upper else .043
            z=seal+(1 if upper else -1)*height*shape*v
            y=-.420-.040*shape-.018*shape*sin(pi*v)
            vs.append((u*.175,y,z))
    for j in range(RR-1):
        for i in range(C-1):
            a=j*C+i;fs.append((a,a+1,a+1+C,a+C))
    surface('Upper lip' if upper else 'Lower lip',vs,fs,lip if upper else lip2,'upperLip' if upper else 'lowerLip')

# Asymmetric sleek bob, continuous cap and layered sculpted strands.
vs=[];fs=[];N=72;R=27
for j in range(R):
    v=j/(R-1)
    for i in range(N):
        theta=2*pi*i/N;front=cos(theta)
        # Side part exposes the central forehead and falls beside the jaw.
        bottom=1.48+.67*(max(0,front)**.72)+.055*sin(theta)*max(0,front)
        z=2.56-(2.56-bottom)*v
        if z>2.49:
            size=max(.001,(2.56-z)/.07);w=.10*size;d=.11*size
        else:
            w=interpolate(z,profile,1)+.057
            d=interpolate(z,profile,2)+.09
        x=w*sin(theta);y=-d*cos(theta)+.017
        vs.append((x,y,z))
for j in range(R-1):
    for i in range(N):
        a=j*N+i;b=j*N+(i+1)%N;fs.append((a,b,b+N,a+N))
surface('Asymmetric hair cap',vs,fs,hair)
# Broad directional locks create a shaped swept fringe and outline.
for side in (-1,1):
    for k in range(6):
        shift=k*.035
        tube('Swept temple lock',[(side*(.14+shift),-.34+shift,2.43),
             (side*(.44+shift*.44),-.39+shift*.6,2.22),
             (side*(.56+shift*.22),-.28+shift*.6,1.94),
             (side*(.53+shift*.22),-.16+shift*.65,1.55+k*.025)],
             [.024,.055,.061,.009],hair if k%3 else hairShine)
for k in range(5):
    tube('Crown sweep',[(.05+k*.035,-.33,2.37+k*.013),(-.12+k*.035,-.45,2.43+k*.008),
         (-.33+k*.018,-.47,2.29+k*.02),(-.49+k*.017,-.41,2.25+k*.010)],
         [.008,.022,.026,.005],hairShine if k%3==0 else hair)

# Export an indexed mesh with vertex positions/normals in WebGL coordinates.
bpy.context.view_layer.update()
groups=[]
for obj,mat,group in meshes:
    mesh=obj.data;mesh.calc_loop_triangles()
    M=obj.matrix_world;normal_matrix=M.to_3x3().inverted().transposed()
    vs=[]
    for v in mesh.vertices:
        p=M@v.co;n=(normal_matrix@v.normal).normalized()
        vs.extend([round(p.x,4),round(p.z,4),round(-p.y,4),round(n.x,4),round(n.z,4),round(-n.y,4)])
    indices=[i for tri in mesh.loop_triangles for i in tri.vertices]
    groups.append({"group":group,"color":[round(x,4) for x in mat.diffuse_color[:3]],"vertices":vs,"indices":indices})
root=Path.cwd()
group_codes={'body':0,'head':1,'eyeL':2,'eyeR':3,'mouth':4,'teeth':5,'upperLip':6,'lowerLip':7}
packed=bytearray(b'ID7M'+struct.pack('<H',len(groups)))
for mesh in groups:
    vertices=mesh['vertices']; indices=mesh['indices']
    packed.extend(struct.pack('<BBBBII',group_codes[mesh['group']],*[round(c*255) for c in mesh['color']],len(vertices)//6,len(indices)))
    packed.extend(struct.pack('<'+'h'*len(vertices),*[round(v*4096) for v in vertices]))
    packed.extend(struct.pack('<'+'H'*len(indices),*indices))
(root/'frontend/assets/id7m-human.bin.gz').write_bytes(gzip.compress(packed,compresslevel=9,mtime=0))
print('Exported',len(groups),'meshes')
# Actual model preview (not website screenshot).
def light(name,location,power,color,size):
    bpy.ops.object.light_add(type='AREA',location=location)
    o=bpy.context.object;o.name=name;o.data.energy=power;o.data.color=color;o.data.shape='DISK';o.data.size=size
    o.rotation_euler=(Vector((0,0,1.5))-o.location).to_track_quat('-Z','Y').to_euler()
light('Key',(-3,-4,4),500,(.87,.95,1),4)
light('Rim',(3,0,3),450,(.18,.72,1),3)
light('Fill',(2,-4,1.5),180,(.86,.76,1),3)
bpy.ops.object.camera_add(location=(0,-7,1.55))
c=bpy.context.object;c.rotation_euler=(Vector((0,0,1.28))-c.location).to_track_quat('-Z','Y').to_euler()
c.data.type='ORTHO';c.data.ortho_scale=3.02;bpy.context.scene.camera=c
scene=bpy.context.scene;scene.render.engine='CYCLES';scene.cycles.samples=24;scene.cycles.use_denoising=False
scene.render.resolution_x=600;scene.render.resolution_y=600;scene.render.resolution_percentage=100
scene.world.color=(.04,.05,.08)
scene.render.filepath=str(root/'avatar-preview.png')
bpy.ops.render.render(write_still=True)
