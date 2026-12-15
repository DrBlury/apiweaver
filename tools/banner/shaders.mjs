export const bandVertex = /* glsl */ `
 attribute vec3 travel;
 uniform vec3 spine[96];
 varying float shadow;
 varying vec3 vN,vT,vP;
 varying vec2 coord;
 void main(){
   vN=normalize(normalMatrix*normal);
   vT=normalize(normalMatrix*travel);
   vP=(modelMatrix*vec4(position,1.)).xyz;
   // Approximate soft occlusion from other sections of the same knot.
   float disk=0.;
   for(int i=0;i<96;i++){
     vec3 to=(modelMatrix*vec4(spine[i]-position,0.)).xyz;
     vec2 q=to.xy-to.z*vec2(-.12,.28);
     float strength=smoothstep(.72,1.3,to.z)*(1.-smoothstep(.65,3.8,to.z)*.73);
     disk=max(disk,strength*(1.-smoothstep(.24,1.32,dot(q,q))));
   }
   shadow=1.-.91*disk;
   coord=uv;
   gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);
 }`;

export const bandFragment = /* glsl */ `
 varying vec3 vN,vT,vP;
 varying vec2 coord;
 varying float shadow;
 uniform float phase;
 const float tau=6.28318530718;
 // Reflections of the photography studio's long softboxes. Their movement
 // across the bevel is independent of the small turn of the object.
 float panel(float x,float softness){return exp(-x*x/softness);}
 void main(){
   vec3 N=normalize(vN),Tn=normalize(vT);
   vec3 V=normalize(vec3(0.,0.,14.)-vP);
   float d=max(0.,2.*min(coord.y,1.-coord.y));
   float u=coord.x;
   float t=tau*phase;
   float violet=1.-smoothstep(.247,.335,u)+smoothstep(.64,.72,u)-smoothstep(1.34,1.52,u)+smoothstep(1.985,2.,u);
   vec3 R=reflect(-V,N);
   float near=smoothstep(-1.6,1.3,vP.z);
   float fresnel=pow(1.-clamp(dot(N,V),0.,1.),2.);
   float twist=dot(Tn,vec3(.1,.14,.08));
   float overhead=panel(dot(R,vec3(.34,.79,-.33))-.35-.08*sin(t),.046);
   float strip=panel(dot(R,vec3(.86,-.45,.38))-.08*cos(t+.28)-.09,.032);
   float edge=panel(dot(R,vec3(.84,.24,-.58))-.40-.08*cos(t),.016);
   float kick=panel(R.y+.81-.11*cos(t-.65),.027);
   float reflection=.78*overhead+.52*strip+.57*edge+.50*kick;
   float peak=pow(.5+.5*cos((u+.014*sin(t)+twist*.08)*3.*tau+1.79),9.);
   float shadowLine=1.-.52*smoothstep(-.05,-.005,R.y)*(1.-smoothstep(.045,.15,R.y));
   float brightbox=panel(u-.462-.023*sin(t+.4)+.017*coord.y,.0015)
        +.83*panel(u-1.886-.012*cos(t+.45)+.01*coord.y,.00085)
        +.52*panel(u-1.108+.021*sin(t)+.032*coord.y,.0022)
        +.59*panel(u-1.413+.013*cos(t+.8)-.01*coord.y,.0012);
   float darkbox=panel(u-.6+.012*sin(t-.46),.00086)+panel(u-1.80-.015*cos(t),.0025);
   float light=(.042+reflection*.61+.26*peak+.72*brightbox)*shadowLine;
   light*=1.-.81*darkbox;
   float hairline=sin(172.*d+u*tau)*sin(80.*d+u*tau)*.009;
   float ripple=hairline+.046*cos(5.*d+twist*5.);
   float sheen=.05+.13*near+.1*fresnel+ripple;
   vec3 chrome=vec3(.063,.057,.086)+vec3(.84,.83,.94)*light+vec3(.20,.17,.22)*sheen;
   vec3 glass=vec3(.111,.077,.16)+vec3(.70,.552,.82)*light+vec3(.39,.22,.85)*sheen;
   float path=pow(.5+.5*cos(u*3.*tau-t-.53),16.);
   vec3 accent=vec3(.55,.21,.97);
   glass+=accent*(.15*path+.18*panel(d,.008));
   vec3 pigment=mix(chrome,glass,violet);
   vec3 col=pigment*pigment*(.68+.46*near)*(.08+.92*shadow);
   // A narrow inner seam and two separate rolled edges catch the light.
   float ledge=panel(d-.026,.00019)+.68*panel(d-.10,.000125);
   float chamfer=(1.-smoothstep(.038,.061,d))*(.12+reflection+path);
   col*=1.-.84*panel(d-.069,.00032);
   col+=vec3(.36,.27,.54)*.27*panel(d-.146,.000095);
   col+=vec3(.79,.48,1.)*.8*pow(fresnel,2.4)*violet;
   float inside=panel(u-1.30-.031*sin(t),.0017)+panel(u-.176+.022*cos(t),.004)+panel(u-.735+.017*cos(t-.69),.003);
   col+=vec3(.38,.083,.80)*inside*(.45+.40*path)*smoothstep(.0,.28,d);
   col+=mix(vec3(.58,.57,.72),vec3(.55,.19,1.),violet)*chamfer;
   col+=mix(vec3(.96,.91,1.),vec3(.89,.7,1.1),violet)*ledge*(.2+.65*reflection+.64*path);
   col+=mix(vec3(.13,.12,.19),vec3(.21,.06,.47),violet)*fresnel;
   col+=vec3(.52,.39,.87)*.24*panel(d-.14,.0015)*path;
   gl_FragColor=vec4(col,1.);
 }`;

export const postVertex = /* glsl */ `varying vec2 q; void main(){ q=uv; gl_Position=vec4(position.xy,0.,1.); }`;

export const blurFragment = /* glsl */ `
 varying vec2 q;uniform sampler2D source;uniform vec2 stepSize;uniform float cut;
 void main(){
   vec4 c=texture2D(source,q)*.227027;
   c+=(texture2D(source,q+1.384615*stepSize)+texture2D(source,q-1.384615*stepSize))*.316216;
   c+=(texture2D(source,q+3.230769*stepSize)+texture2D(source,q-3.230769*stepSize))*.070270;
   gl_FragColor=max(c-vec4(cut),vec4(0.));
 }`;

export const studioFragment = /* glsl */ `
 varying vec2 q;
 uniform sampler2D image,b0,b1,b2,b3;

 float spot(vec2 center,vec2 size){
   vec2 d=(q-center)/size;
   return exp(-dot(d,d));
 }
 void main(){
   vec3 backdrop=vec3(.058,.052,.086);
   backdrop+=vec3(.047,.040,.072)*spot(vec2(.73,.38),vec2(.33,.86));
   backdrop+=vec3(.200,.087,.286)*spot(vec2(1.05,.72),vec2(.205,.64));
   backdrop+=vec3(.078,.050,.107)*spot(vec2(.91,.18),vec2(.2,.15));
   vec2 d=abs(fract((q-.5)*vec2(12.,9.5)+.5)-.5);
   vec2 g=1.-smoothstep(vec2(0.),fwidth(d)*1.3,d);
   backdrop+=max(g.x,g.y)*vec3(.034,.031,.047)*.67;
   float floorMask=1.-smoothstep(.085,.20,q.y);
   backdrop*=1.-.34*floorMask;
   backdrop*=1.-.95*spot(vec2(.699,.133),vec2(.173,.025));
   // Bounce the defocused rim light onto the dark contact plane.
   float y=q.y-.144;
   vec2 r=vec2(q.x,.146-y*.44);
   vec3 light=texture2D(b1,r).rgb*.65+texture2D(b2,r).rgb*.21+texture2D(b3,r).rgb*.07;
   float footLight=texture2D(b2,vec2(q.x,.16)).b;
   backdrop+=sqrt(max(light,vec3(0.)))*exp(-abs(y)*32.)*(1.-smoothstep(.003,.018,y));
   backdrop+=vec3(.41,.148,.69)*sqrt(footLight)*exp(-abs(y)*24.);
   vec3 floorLight=texture2D(b1,vec2(q.x,.143-y*.62)).rgb;
   backdrop+=sqrt(floorLight)*vec3(.34,.20,.57)*exp(-abs(y)*13.)*(1.-smoothstep(-.05,.001,y));
   vec4 obj=texture2D(image,q);
   vec3 glow=texture2D(b0,q).rgb*.20+texture2D(b1,q).rgb*.22+texture2D(b2,q).rgb*.16+texture2D(b3,q).rgb*.07;
   vec3 result=backdrop*backdrop*(1.-obj.a)+obj.rgb+glow*vec3(.19,.13,.255);
   result=pow(result/(1.+result*.43),vec3(.5));
   gl_FragColor=vec4(result,1.);
 }`;
