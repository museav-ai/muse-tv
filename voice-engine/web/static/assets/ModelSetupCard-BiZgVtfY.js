import{$t as e,Dt as t,F as n,G as r,Gn as i,I as a,In as o,Jt as s,K as c,Lt as l,Nt as u,Ot as d,Qt as f,Sn as p,U as m,Un as h,Wn as g,X as _,an as v,bn as y,c as b,en as x,in as S,jt as C,n as w,nn as T,sn as E,t as D,tn as O,vn as k,yn as A}from"./_plugin-vue_export-helper-dIZRH3SI.js";import{a as j,c as M,o as N,s as P}from"./Input-D2BLphsk.js";import{a as F}from"./replaceable-8Q823-do.js";import{C as I,n as L,s as ee}from"./index-DAOOuS_M.js";var te=[`id`],R=[`stop-color`],z=[`stop-color`],B=[`viewBox`],V=[`d`,`stroke-width`],H=[`d`,`stroke-width`],U={success:(y(),x(N)),error:(y(),x(M)),warning:(y(),x(j)),info:(y(),x(P))},W=E({name:`ProgressCircle`,props:{clsPrefix:{type:String,required:!0},status:{type:String,required:!0},strokeWidth:{type:Number,required:!0},fillColor:[String,Object],railColor:String,railStyle:[String,Object],percentage:{type:Number,default:0},offsetDegree:{type:Number,default:0},showIndicator:{type:Boolean,required:!0},indicatorTextColor:String,unit:String,viewBoxWidth:{type:Number,required:!0},gapDegree:{type:Number,required:!0},gapOffsetDegree:{type:Number,default:0}},setup(t,{slots:n}){let r=f(()=>{let e=`gradient`,{fillColor:n}=t;return typeof n==`object`?`${e}-${l(JSON.stringify(n))}`:e});function i(e,n,i,a){let{gapDegree:o,viewBoxWidth:s,strokeWidth:c}=t,l=50+c/2,u=`M ${l},${l} m 0,50
      a 50,50 0 1 1 0,-100
      a 50,50 0 1 1 0,100`,d=Math.PI*2*50;return{pathString:u,pathStyle:{stroke:a===`rail`?i:typeof t.fillColor==`object`?`url(#${r.value})`:i,strokeDasharray:`${Math.min(e,100)/100*(d-o)}px ${s*8}px`,strokeDashoffset:`-${o/2}px`,transformOrigin:n?`center`:void 0,transform:n?`rotate(${n}deg)`:void 0}}}let a=()=>{let n=typeof t.fillColor==`object`,i=n?t.fillColor.stops[0]:``,a=n?t.fillColor.stops[1]:``;return n&&(y(),T(`defs`,null,[e(`linearGradient`,{id:r.value,x1:`0%`,y1:`100%`,x2:`100%`,y2:`0%`},[e(`stop`,{offset:`0%`,"stop-color":i},null,8,R),e(`stop`,{offset:`100%`,"stop-color":a},null,8,z)],8,te)]))};return()=>{let{fillColor:r,railColor:o,strokeWidth:l,offsetDegree:u,status:d,percentage:f,showIndicator:p,indicatorTextColor:h,unit:_,gapOffsetDegree:v,clsPrefix:b}=t,{pathString:S,pathStyle:C}=i(100,0,o,`rail`),{pathString:w,pathStyle:E}=i(f,u,r,`fill`),D=100+l;return y(),T(`div`,{class:m(`${b}-progress-content`),role:`none`},[e(`div`,{class:m(`${b}-progress-graph`),"aria-hidden":!0},[e(`div`,{class:m(`${b}-progress-graph-circle`),style:g({transform:v?`rotate(${v}deg)`:void 0})},[(y(),T(`svg`,{viewBox:`0 0 ${D} ${D}`},[c(()=>a()),e(`g`,null,[e(`path`,{class:m(`${b}-progress-graph-circle-rail`),d:S,"stroke-width":l,"stroke-linecap":`round`,fill:`none`,style:g(C)},null,14,V)]),e(`g`,null,[e(`path`,{class:m([`${b}-progress-graph-circle-fill`,f===0&&`${b}-progress-graph-circle-fill--empty`]),d:w,"stroke-width":l,"stroke-linecap":`round`,fill:`none`,style:g(E)},null,14,H)])],8,B))],6)],2),p?(y(),T(`div`,{key:0},[n.default?(y(),T(`div`,{key:0,class:m(`${b}-progress-custom-content`),role:`none`},[c(()=>n.default())],2)):(y(),T(s,{key:1},[d==="default"?(y(),T(`div`,{key:1,class:m(`${b}-progress-text`),style:g({color:h}),role:`none`},[e(`span`,{class:m(`${b}-progress-text__percentage`)},[c(()=>f)],2),e(`span`,{class:m(`${b}-progress-text__unit`)},[c(()=>_)],2)],6)):(y(),T(`div`,{key:0,class:m(`${b}-progress-icon`),"aria-hidden":!0},[(y(),x(F,{clsPrefix:b},{default:()=>U[d]},1032,[`clsPrefix`]))],2))],64))])):c(()=>null)],2)}}}),G={success:(y(),x(N)),error:(y(),x(M)),warning:(y(),x(j)),info:(y(),x(P))},K=E({name:`ProgressLine`,props:{clsPrefix:{type:String,required:!0},percentage:{type:Number,default:0},railColor:String,railStyle:[String,Object],fillColor:[String,Object],status:{type:String,required:!0},indicatorPlacement:{type:String,required:!0},indicatorTextColor:String,unit:{type:String,default:`%`},processing:{type:Boolean,required:!0},showIndicator:{type:Boolean,required:!0},height:[String,Number],railBorderRadius:[String,Number],fillBorderRadius:[String,Number]},setup(t,{slots:n}){let r=f(()=>I(t.height)),i=f(()=>typeof t.fillColor==`object`?`linear-gradient(to right, ${t.fillColor?.stops[0]} , ${t.fillColor?.stops[1]})`:t.fillColor),a=f(()=>t.railBorderRadius===void 0?t.height===void 0?``:I(t.height,{c:.5}):I(t.railBorderRadius)),o=f(()=>t.fillBorderRadius===void 0?t.railBorderRadius===void 0?t.height===void 0?``:I(t.height,{c:.5}):I(t.railBorderRadius):I(t.fillBorderRadius));return()=>{let{indicatorPlacement:l,railColor:u,railStyle:d,percentage:f,unit:p,indicatorTextColor:h,status:_,showIndicator:v,processing:b,clsPrefix:S}=t;return y(),T(`div`,{class:m(`${S}-progress-content`),role:`none`},[e(`div`,{class:m(`${S}-progress-graph`),"aria-hidden":!0},[e(`div`,{class:m([`${S}-progress-graph-line`,{[`${S}-progress-graph-line--indicator-${l}`]:!0}])},[e(`div`,{class:m(`${S}-progress-graph-line-rail`),style:g([{backgroundColor:u,height:r.value,borderRadius:a.value},d])},[e(`div`,{class:m([`${S}-progress-graph-line-fill`,b&&`${S}-progress-graph-line-fill--processing`]),style:g({maxWidth:`${t.percentage}%`,background:i.value,height:r.value,lineHeight:r.value,borderRadius:o.value})},[l===`inside`?(y(),T(`div`,{key:0,class:m(`${S}-progress-graph-line-indicator`),style:g({color:h})},[n.default?(y(),T(s,{key:0},[c(()=>n.default())],64)):(y(),T(s,{key:1},[c(()=>`${f}${p}`)],64))],6)):c(()=>null)],6)],6)],2)],2),v&&l===`outside`?(y(),T(`div`,{key:0},[n.default?(y(),T(`div`,{key:0,class:m(`${S}-progress-custom-content`),style:g({color:h}),role:`none`},[c(()=>n.default())],6)):(y(),T(s,{key:1},[_==="default"?(y(),T(`div`,{key:0,role:`none`,class:m(`${S}-progress-icon ${S}-progress-icon--as-text`),style:g({color:h})},[c(()=>f),c(()=>p)],6)):(y(),T(`div`,{key:1,class:m(`${S}-progress-icon`),"aria-hidden":!0},[(y(),x(F,{clsPrefix:S},{default:()=>G[_]},1032,[`clsPrefix`]))],2))],64))])):c(()=>null)],2)}}}),q=[`id`],J=[`stop-color`],Y=[`stop-color`],X=[`d`,`stroke-width`],Z=[`d`,`stroke-width`],ne=[`viewBox`];function Q(e,t,n=100){return`m ${n/2} ${n/2-e} a ${e} ${e} 0 1 1 0 ${2*e} a ${e} ${e} 0 1 1 0 -${2*e}`}var re=E({name:`ProgressMultipleCircle`,props:{clsPrefix:{type:String,required:!0},viewBoxWidth:{type:Number,required:!0},percentage:{type:Array,default:[0]},strokeWidth:{type:Number,required:!0},circleGap:{type:Number,required:!0},showIndicator:{type:Boolean,required:!0},fillColor:{type:Array,default:()=>[]},railColor:{type:Array,default:()=>[]},railStyle:{type:Array,default:()=>[]}},setup(t,{slots:n}){let r=f(()=>t.percentage.map((e,n)=>`${Math.PI*e/100*(t.viewBoxWidth/2-t.strokeWidth/2*(1+2*n)-t.circleGap*n)*2}, ${t.viewBoxWidth*8}`)),i=(n,r)=>{let i=t.fillColor[r],a=typeof i==`object`?i.stops[0]:``,o=typeof i==`object`?i.stops[1]:``;return typeof t.fillColor[r]==`object`&&(y(),T(`linearGradient`,{id:`gradient-${r}`,x1:`100%`,y1:`0%`,x2:`0%`,y2:`100%`},[e(`stop`,{offset:`0%`,"stop-color":a},null,8,J),e(`stop`,{offset:`100%`,"stop-color":o},null,8,Y)],8,q))};return()=>{let{viewBoxWidth:a,strokeWidth:o,circleGap:s,showIndicator:l,fillColor:u,railColor:d,railStyle:f,percentage:p,clsPrefix:h}=t;return y(),T(`div`,{class:m(`${h}-progress-content`),role:`none`},[e(`div`,{class:m(`${h}-progress-graph`),"aria-hidden":!0},[e(`div`,{class:m(`${h}-progress-graph-circle`)},[(y(),T(`svg`,{viewBox:`0 0 ${a} ${a}`},[e(`defs`,null,[c(()=>p.map((e,t)=>i(e,t)))]),c(()=>p.map((t,n)=>(y(),T(`g`,{key:n},[e(`path`,{class:m(`${h}-progress-graph-circle-rail`),d:Q(a/2-o/2*(1+2*n)-s*n,o,a),"stroke-width":o,"stroke-linecap":`round`,fill:`none`,style:g([{strokeDashoffset:0,stroke:d[n]},f[n]])},null,14,X),e(`path`,{class:m([`${h}-progress-graph-circle-fill`,t===0&&`${h}-progress-graph-circle-fill--empty`]),d:Q(a/2-o/2*(1+2*n)-s*n,o,a),"stroke-width":o,"stroke-linecap":`round`,fill:`none`,style:g({strokeDasharray:r.value[n],strokeDashoffset:0,stroke:typeof u[n]==`object`?`url(#gradient-${n})`:u[n]})},null,14,Z)]))))],8,ne))],2)],2),l&&n.default?(y(),T(`div`,{key:0},[e(`div`,{class:m(`${h}-progress-text`)},[c(()=>n.default())],2)])):c(()=>null)],2)}}}),ie=t([d(`progress`,{display:`inline-block`},[d(`progress-icon`,`
 color: var(--n-icon-color);
 transition: color .3s var(--n-bezier);
 `),C(`line`,`
 width: 100%;
 display: block;
 `,[d(`progress-content`,`
 display: flex;
 align-items: center;
 `,[d(`progress-graph`,{flex:1})]),d(`progress-custom-content`,{marginLeft:`14px`}),d(`progress-icon`,`
 width: 30px;
 padding-left: 14px;
 height: var(--n-icon-size-line);
 line-height: var(--n-icon-size-line);
 font-size: var(--n-icon-size-line);
 `,[C(`as-text`,`
 color: var(--n-text-color-line-outer);
 text-align: center;
 width: 40px;
 font-size: var(--n-font-size);
 padding-left: 4px;
 transition: color .3s var(--n-bezier);
 `)])]),C(`circle, dashboard`,{width:`120px`},[d(`progress-custom-content`,`
 position: absolute;
 left: 50%;
 top: 50%;
 transform: translateX(-50%) translateY(-50%);
 display: flex;
 align-items: center;
 justify-content: center;
 `),d(`progress-text`,`
 position: absolute;
 left: 50%;
 top: 50%;
 transform: translateX(-50%) translateY(-50%);
 display: flex;
 align-items: center;
 color: inherit;
 font-size: var(--n-font-size-circle);
 color: var(--n-text-color-circle);
 font-weight: var(--n-font-weight-circle);
 transition: color .3s var(--n-bezier);
 white-space: nowrap;
 `),d(`progress-icon`,`
 position: absolute;
 left: 50%;
 top: 50%;
 transform: translateX(-50%) translateY(-50%);
 display: flex;
 align-items: center;
 color: var(--n-icon-color);
 font-size: var(--n-icon-size-circle);
 `)]),C(`multiple-circle`,`
 width: 200px;
 color: inherit;
 `,[d(`progress-text`,`
 font-weight: var(--n-font-weight-circle);
 color: var(--n-text-color-circle);
 position: absolute;
 left: 50%;
 top: 50%;
 transform: translateX(-50%) translateY(-50%);
 display: flex;
 align-items: center;
 justify-content: center;
 transition: color .3s var(--n-bezier);
 `)]),d(`progress-content`,{position:`relative`}),d(`progress-graph`,{position:`relative`},[d(`progress-graph-circle`,[t(`svg`,{verticalAlign:`bottom`}),d(`progress-graph-circle-fill`,`
 stroke: var(--n-fill-color);
 transition:
 opacity .3s var(--n-bezier),
 stroke .3s var(--n-bezier),
 stroke-dasharray .3s var(--n-bezier);
 `,[C(`empty`,{opacity:0})]),d(`progress-graph-circle-rail`,`
 transition: stroke .3s var(--n-bezier);
 overflow: hidden;
 stroke: var(--n-rail-color);
 `)]),d(`progress-graph-line`,[C(`indicator-inside`,[d(`progress-graph-line-rail`,`
 height: 16px;
 line-height: 16px;
 border-radius: 10px;
 `,[d(`progress-graph-line-fill`,`
 height: inherit;
 border-radius: 10px;
 `),d(`progress-graph-line-indicator`,`
 background: #0000;
 white-space: nowrap;
 text-align: right;
 margin-left: 14px;
 margin-right: 14px;
 height: inherit;
 font-size: 12px;
 color: var(--n-text-color-line-inner);
 transition: color .3s var(--n-bezier);
 `)])]),C(`indicator-inside-label`,`
 height: 16px;
 display: flex;
 align-items: center;
 `,[d(`progress-graph-line-rail`,`
 flex: 1;
 transition: background-color .3s var(--n-bezier);
 `),d(`progress-graph-line-indicator`,`
 background: var(--n-fill-color);
 font-size: 12px;
 transform: translateZ(0);
 display: flex;
 vertical-align: middle;
 height: 16px;
 line-height: 16px;
 padding: 0 10px;
 border-radius: 10px;
 position: absolute;
 white-space: nowrap;
 color: var(--n-text-color-line-inner);
 transition:
 right .2s var(--n-bezier),
 color .3s var(--n-bezier),
 background-color .3s var(--n-bezier);
 `)]),d(`progress-graph-line-rail`,`
 position: relative;
 overflow: hidden;
 height: var(--n-rail-height);
 border-radius: 5px;
 background-color: var(--n-rail-color);
 transition: background-color .3s var(--n-bezier);
 `,[d(`progress-graph-line-fill`,`
 background: var(--n-fill-color);
 position: relative;
 border-radius: 5px;
 height: inherit;
 width: 100%;
 max-width: 0%;
 transition:
 background-color .3s var(--n-bezier),
 max-width .2s var(--n-bezier);
 `,[C(`processing`,[t(`&::after`,`
 content: "";
 background-image: var(--n-line-bg-processing);
 animation: progress-processing-animation 2s var(--n-bezier) infinite;
 `)])])])])])]),t(`@keyframes progress-processing-animation`,`
 0% {
 position: absolute;
 left: 0;
 top: 0;
 bottom: 0;
 right: 100%;
 opacity: 1;
 }
 66% {
 position: absolute;
 left: 0;
 top: 0;
 bottom: 0;
 right: 0;
 opacity: 0;
 }
 100% {
 position: absolute;
 left: 0;
 top: 0;
 bottom: 0;
 right: 0;
 opacity: 0;
 }
 `)]),ae=[`aria-valuenow`,`role`],oe={...n.props,processing:Boolean,type:{type:String,default:`line`},gapDegree:Number,gapOffsetDegree:Number,status:{type:String,default:`default`},railColor:[String,Array],railStyle:[String,Array],color:[String,Array,Object],viewBoxWidth:{type:Number,default:100},strokeWidth:{type:Number,default:7},percentage:[Number,Array],unit:{type:String,default:`%`},showIndicator:{type:Boolean,default:!0},indicatorPosition:{type:String,default:`outside`},indicatorPlacement:{type:String,default:`outside`},indicatorTextColor:String,circleGap:{type:Number,default:1},height:Number,borderRadius:[String,Number],fillBorderRadius:[String,Number],offsetDegree:Number},se=E({name:`Progress`,props:oe,setup(e){let t=f(()=>e.indicatorPlacement||e.indicatorPosition),r=f(()=>{if(e.gapDegree||e.gapDegree===0)return e.gapDegree;if(e.type===`dashboard`)return 75}),{mergedClsPrefixRef:i,inlineThemeDisabled:o}=_(e),s=n(`Progress`,`-progress`,ie,ee,e,i),c=f(()=>{let{status:t}=e,{common:{cubicBezierEaseInOut:n},self:{fontSize:r,fontSizeCircle:i,railColor:a,railHeight:o,iconSizeCircle:c,iconSizeLine:l,textColorCircle:d,textColorLineInner:f,textColorLineOuter:p,lineBgProcessing:m,fontWeightCircle:h,[u(`iconColor`,t)]:g,[u(`fillColor`,t)]:_}}=s.value;return{"--n-bezier":n,"--n-fill-color":_,"--n-font-size":r,"--n-font-size-circle":i,"--n-font-weight-circle":h,"--n-icon-color":g,"--n-icon-size-circle":c,"--n-icon-size-line":l,"--n-line-bg-processing":m,"--n-rail-color":a,"--n-rail-height":o,"--n-text-color-circle":d,"--n-text-color-line-inner":f,"--n-text-color-line-outer":p}}),l=o?a(`progress`,f(()=>e.status[0]),c,e):void 0;return{mergedClsPrefix:i,mergedIndicatorPlacement:t,gapDeg:r,cssVars:o?void 0:c,themeClass:l?.themeClass,onRender:l?.onRender}},render(){let{type:e,cssVars:t,indicatorTextColor:n,showIndicator:i,status:a,railColor:o,railStyle:l,color:u,percentage:d,viewBoxWidth:f,strokeWidth:p,mergedIndicatorPlacement:h,unit:_,borderRadius:v,fillBorderRadius:b,height:S,processing:C,circleGap:w,mergedClsPrefix:E,gapDeg:D,gapOffsetDegree:O,themeClass:k,$slots:A,onRender:j}=this;return j?.(),y(),T(`div`,{class:m([k,`${E}-progress`,`${E}-progress--${e}`,`${E}-progress--${a}`]),style:g(t),"aria-valuemax":100,"aria-valuemin":0,"aria-valuenow":d,role:e===`circle`||e===`line`||e===`dashboard`?`progressbar`:`none`},[e===`circle`||e===`dashboard`?(y(),x(W,{key:0,clsPrefix:E,status:a,showIndicator:i,indicatorTextColor:n,railColor:o,fillColor:u,railStyle:l,offsetDegree:this.offsetDegree,percentage:d,viewBoxWidth:f,strokeWidth:p,gapDegree:D===void 0?e===`dashboard`?75:0:D,gapOffsetDegree:O,unit:_},r(A),1032,[`clsPrefix`,`status`,`showIndicator`,`indicatorTextColor`,`railColor`,`fillColor`,`railStyle`,`offsetDegree`,`percentage`,`viewBoxWidth`,`strokeWidth`,`gapDegree`,`gapOffsetDegree`,`unit`])):(y(),T(s,{key:1},[e===`line`?(y(),x(K,{key:0,clsPrefix:E,status:a,showIndicator:i,indicatorTextColor:n,railColor:o,fillColor:u,railStyle:l,percentage:d,processing:C,indicatorPlacement:h,unit:_,fillBorderRadius:b,railBorderRadius:v,height:S},r(A),1032,[`clsPrefix`,`status`,`showIndicator`,`indicatorTextColor`,`railColor`,`fillColor`,`railStyle`,`percentage`,`processing`,`indicatorPlacement`,`unit`,`fillBorderRadius`,`railBorderRadius`,`height`])):(y(),T(s,{key:1},[e===`multiple-circle`?(y(),x(re,{key:0,clsPrefix:E,strokeWidth:p,railColor:o,fillColor:u,railStyle:l,viewBoxWidth:f,percentage:d,showIndicator:i,circleGap:w},r(A),1032,[`clsPrefix`,`strokeWidth`,`railColor`,`fillColor`,`railStyle`,`viewBoxWidth`,`percentage`,`showIndicator`,`circleGap`])):c(()=>null)],64))],64))],14,ae)}}),ce={class:`setup-head`},le={class:`setup-title-wrap`},ue={class:`setup-title`},de={class:`setup-sub`},fe=[`disabled`],pe={key:0,class:`setup-progress`},$={class:`progress-meta`},me={key:1,class:`setup-now`},he=[`onClick`],ge=3.4,_e=D(E({__name:`ModelSetupCard`,props:{model:{default:`Base`}},setup(t){let n=t,r=f(()=>n.model===`Base`?`Base 基础模型`:`VoiceDesign 音色设计模型`),a=o(!1),c=o({}),l=o([]),u=f(()=>c.value.running||c.value.downloading?`首次下载要十几分钟。这期间下面这些功能照常可用。`:n.model===`Base`?`本地推理的模型权重，下载后语音合成永久免费、不限量、不出本机。`:`只有「用一句话凭空捏音色」需要它。只想克隆已有音色的话不用下。`),d=[{name:`library`,label:`生成库`,match:`生成库`},{name:`ops`,label:`成本与健康`,match:`成本与健康`}],m=f(()=>d.filter(e=>l.value.some(t=>t.includes(e.match)))),g=async()=>{try{let e=await w.modelDownloadStatus();c.value=e.models[n.model]||{},l.value=e.can_do_now}catch{}},_=async()=>{a.value=!0;try{let e=await w.startModelDownload(n.model);window.$message?.info(e.detail),await g()}catch(e){window.$message?.error(await b(e))}finally{a.value=!1}},x=0,C=async()=>{await g(),x=window.setTimeout(C,c.value.running||c.value.downloading?5e3:2e4)};return k(C),A(()=>clearTimeout(x)),(t,n)=>{let o=se;return y(),T(`section`,{class:h([`setup-card`,{"is-downloading":c.value.running||c.value.downloading}])},[e(`div`,ce,[v(L,{name:c.value.running||c.value.downloading?`download`:`warning`,size:`lg`},null,8,[`name`]),e(`div`,le,[e(`h3`,ue,i(c.value.running||c.value.downloading?`${r.value}下载中`:`${r.value}还没下载`),1),e(`p`,de,i(u.value),1)]),!c.value.running&&!c.value.downloading?(y(),T(`button`,{key:0,class:`dl-btn`,disabled:a.value,onClick:_},[v(L,{name:`download`,size:`sm`}),e(`span`,null,i(a.value?`正在启动…`:`下载（约 ${ge} GB）`),1)],8,fe)):O(``,!0)]),c.value.running||c.value.downloading?(y(),T(`div`,pe,[v(o,{type:`line`,percentage:c.value.percent||0,height:6,"border-radius":999,processing:``},null,8,[`percentage`]),e(`div`,$,[S(i(c.value.downloaded_mb||0)+` / `+i(c.value.total_mb||0)+` MB · 下载在后台跑，`,1),n[0]||=e(`b`,null,`关掉这一页也不会中断`,-1)])])):O(``,!0),l.value.length?(y(),T(`div`,me,[n[1]||=e(`span`,{class:`now-label`},`不用等下载，现在就能用：`,-1),(y(!0),T(s,null,p(m.value,e=>(y(),T(`button`,{key:e.name,class:`now-chip`,onClick:n=>t.$router.push({name:e.name})},[S(i(e.label)+` `,1),v(L,{name:`arrow-right`,size:`sm`})],8,he))),128))])):O(``,!0)],2)}}}),[[`__scopeId`,`data-v-36275542`]]);export{_e as t};