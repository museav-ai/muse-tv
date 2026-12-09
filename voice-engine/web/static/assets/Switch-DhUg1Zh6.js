import{$t as e,A as t,At as n,Bn as r,D as i,Dt as a,F as o,I as s,In as c,K as l,L as u,Mt as d,Nt as f,Ot as p,Qt as m,R as h,S as g,U as _,Wn as v,X as y,_ as b,b as x,bn as S,en as C,fn as w,j as T,jt as E,nn as D,sn as O,y as k}from"./_plugin-vue_export-helper-dIZRH3SI.js";import{i as A,l as j,o as M}from"./replaceable-8Q823-do.js";import{o as N}from"./index-DAOOuS_M.js";function P(e){let{primaryColor:t,opacityDisabled:n,borderRadius:r,textColor3:i}=e;return{...N,iconColor:i,textColor:`white`,loadingColor:t,opacityDisabled:n,railColor:`rgba(0, 0, 0, .14)`,railColorActive:t,buttonBoxShadow:`0 1px 4px 0 rgba(0, 0, 0, 0.3), inset 0 0 1px 0 rgba(0, 0, 0, 0.05)`,buttonColor:`#FFF`,railBorderRadiusSmall:r,railBorderRadiusMedium:r,railBorderRadiusLarge:r,buttonBorderRadiusSmall:r,buttonBorderRadiusMedium:r,buttonBorderRadiusLarge:r,boxShadowFocus:`0 0 0 2px ${h(t,{alpha:.2})}`}}var F={name:`Switch`,common:u,self:P},I=p(`switch`,`
 height: var(--n-height);
 min-width: var(--n-width);
 vertical-align: middle;
 user-select: none;
 -webkit-user-select: none;
 display: inline-flex;
 outline: none;
 justify-content: center;
 align-items: center;
`,[n(`children-placeholder`,`
 height: var(--n-rail-height);
 display: flex;
 flex-direction: column;
 overflow: hidden;
 pointer-events: none;
 visibility: hidden;
 `),n(`rail-placeholder`,`
 display: flex;
 flex-wrap: none;
 `),n(`button-placeholder`,`
 width: calc(1.75 * var(--n-rail-height));
 height: var(--n-rail-height);
 `),p(`base-loading`,`
 position: absolute;
 top: 50%;
 left: 50%;
 transform: translateX(-50%) translateY(-50%);
 font-size: calc(var(--n-button-width) - 4px);
 color: var(--n-loading-color);
 transition: color .3s var(--n-bezier);
 `,[k({left:`50%`,top:`50%`,originalTransform:`translateX(-50%) translateY(-50%)`})]),n(`checked, unchecked`,`
 transition: color .3s var(--n-bezier);
 color: var(--n-text-color);
 box-sizing: border-box;
 position: absolute;
 white-space: nowrap;
 top: 0;
 bottom: 0;
 display: flex;
 align-items: center;
 line-height: 1;
 `),n(`checked`,`
 right: 0;
 padding-right: calc(1.25 * var(--n-rail-height) - var(--n-offset));
 `),n(`unchecked`,`
 left: 0;
 justify-content: flex-end;
 padding-left: calc(1.25 * var(--n-rail-height) - var(--n-offset));
 `),a(`&:focus`,[n(`rail`,`
 box-shadow: var(--n-box-shadow-focus);
 `)]),E(`round`,[n(`rail`,`border-radius: calc(var(--n-rail-height) / 2);`,[n(`button`,`border-radius: calc(var(--n-button-height) / 2);`)])]),d(`disabled`,[d(`icon`,[E(`rubber-band`,[E(`pressed`,[n(`rail`,[n(`button`,`max-width: var(--n-button-width-pressed);`)])]),n(`rail`,[a(`&:active`,[n(`button`,`max-width: var(--n-button-width-pressed);`)])]),E(`active`,[E(`pressed`,[n(`rail`,[n(`button`,`left: calc(100% - var(--n-offset) - var(--n-button-width-pressed));`)])]),n(`rail`,[a(`&:active`,[n(`button`,`left: calc(100% - var(--n-offset) - var(--n-button-width-pressed));`)])])])])])]),E(`active`,[n(`rail`,[n(`button`,`left: calc(100% - var(--n-button-width) - var(--n-offset))`)])]),n(`rail`,`
 overflow: hidden;
 height: var(--n-rail-height);
 min-width: var(--n-rail-width);
 border-radius: var(--n-rail-border-radius);
 cursor: pointer;
 position: relative;
 transition:
 opacity .3s var(--n-bezier),
 background .3s var(--n-bezier),
 box-shadow .3s var(--n-bezier);
 background-color: var(--n-rail-color);
 `,[n(`button-icon`,`
 color: var(--n-icon-color);
 transition: color .3s var(--n-bezier);
 font-size: calc(var(--n-button-height) - 4px);
 position: absolute;
 left: 0;
 right: 0;
 top: 0;
 bottom: 0;
 display: flex;
 justify-content: center;
 align-items: center;
 line-height: 1;
 `,[k()]),n(`button`,`
 align-items: center; 
 top: var(--n-offset);
 left: var(--n-offset);
 height: var(--n-button-height);
 width: var(--n-button-width-pressed);
 max-width: var(--n-button-width);
 border-radius: var(--n-button-border-radius);
 background-color: var(--n-button-color);
 box-shadow: var(--n-button-box-shadow);
 box-sizing: border-box;
 cursor: inherit;
 content: "";
 position: absolute;
 transition:
 background-color .3s var(--n-bezier),
 left .3s var(--n-bezier),
 opacity .3s var(--n-bezier),
 max-width .3s var(--n-bezier),
 box-shadow .3s var(--n-bezier);
 `)]),E(`active`,[n(`rail`,`background-color: var(--n-rail-color-active);`)]),E(`loading`,[n(`rail`,`
 cursor: wait;
 `)]),E(`disabled`,[n(`rail`,`
 cursor: not-allowed;
 opacity: .5;
 `)])]),L=[`aria-checked`,`tabindex`,`onClick`,`onFocus`,`onBlur`,`onKeyup`,`onKeydown`],R={...o.props,size:String,value:{type:[String,Number,Boolean],default:void 0},loading:Boolean,defaultValue:{type:[String,Number,Boolean],default:!1},disabled:{type:Boolean,default:void 0},round:{type:Boolean,default:!0},"onUpdate:value":[Function,Array],onUpdateValue:[Function,Array],checkedValue:{type:[String,Number,Boolean],default:!0},uncheckedValue:{type:[String,Number,Boolean],default:!1},railStyle:Function,rubberBand:{type:Boolean,default:!0},spinProps:Object,onChange:[Function,Array]},z,B=O({name:`Switch`,props:R,slots:Object,setup(e){z===void 0&&(z=typeof CSS<`u`?CSS.supports!==void 0&&CSS.supports(`width`,`max(1px)`):!0);let{mergedClsPrefixRef:t,inlineThemeDisabled:n,mergedComponentPropsRef:i}=y(e),a=o(`Switch`,`-switch`,I,F,e,t),l=g(e,{mergedSize(t){return e.size===void 0?t?t.mergedSize.value:i?.value?.Switch?.size||`medium`:e.size}}),{mergedSizeRef:u,mergedDisabledRef:d}=l,p=c(e.defaultValue),h=r(e,`value`),_=A(h,p),v=m(()=>_.value===e.checkedValue),b=c(!1),x=c(!1),S=m(()=>{let{railStyle:t}=e;if(t)return t({focused:x.value,checked:v.value})});function C(t){let{"onUpdate:value":n,onChange:r,onUpdateValue:i}=e,{nTriggerFormInput:a,nTriggerFormChange:o}=l;n&&T(n,t),i&&T(i,t),r&&T(r,t),p.value=t,a(),o()}function w(){let{nTriggerFormFocus:e}=l;e()}function E(){let{nTriggerFormBlur:e}=l;e()}function D(){e.loading||d.value||(_.value===e.checkedValue?C(e.uncheckedValue):C(e.checkedValue))}function O(){x.value=!0,w()}function k(){x.value=!1,E(),b.value=!1}function N(t){e.loading||d.value||t.key===` `&&(_.value===e.checkedValue?C(e.uncheckedValue):C(e.checkedValue),b.value=!1)}function P(t){e.loading||d.value||t.key===` `&&(t.preventDefault(),b.value=!0)}let L=m(()=>{let{value:e}=u,{self:{opacityDisabled:t,railColor:n,railColorActive:r,buttonBoxShadow:i,buttonColor:o,boxShadowFocus:s,loadingColor:c,textColor:l,iconColor:d,[f(`buttonHeight`,e)]:p,[f(`buttonWidth`,e)]:m,[f(`buttonWidthPressed`,e)]:h,[f(`railHeight`,e)]:g,[f(`railWidth`,e)]:_,[f(`railBorderRadius`,e)]:v,[f(`buttonBorderRadius`,e)]:y},common:{cubicBezierEaseInOut:b}}=a.value,x,S,C;return z?(x=`calc((${g} - ${p}) / 2)`,S=`max(${g}, ${p})`,C=`max(${_}, calc(${_} + ${p} - ${g}))`):(x=j((M(g)-M(p))/2),S=j(Math.max(M(g),M(p))),C=M(g)>M(p)?_:j(M(_)+M(p)-M(g))),{"--n-bezier":b,"--n-button-border-radius":y,"--n-button-box-shadow":i,"--n-button-color":o,"--n-button-width":m,"--n-button-width-pressed":h,"--n-button-height":p,"--n-height":S,"--n-offset":x,"--n-opacity-disabled":t,"--n-rail-border-radius":v,"--n-rail-color":n,"--n-rail-color-active":r,"--n-rail-height":g,"--n-rail-width":_,"--n-width":C,"--n-box-shadow-focus":s,"--n-loading-color":c,"--n-text-color":l,"--n-icon-color":d}}),R=n?s(`switch`,m(()=>u.value[0]),L,e):void 0;return{handleClick:D,handleBlur:k,handleFocus:O,handleKeyup:N,handleKeydown:P,mergedRailStyle:S,pressed:b,mergedClsPrefix:t,mergedValue:_,checked:v,mergedDisabled:d,cssVars:n?void 0:L,themeClass:R?.themeClass,onRender:R?.onRender}},render(){let{mergedClsPrefix:n,mergedDisabled:r,checked:a,mergedRailStyle:o,onRender:s,$slots:c}=this;s?.();let{checked:u,unchecked:d,icon:f,"checked-icon":p,"unchecked-icon":m}=c,h=!(i(f)&&i(p)&&i(m));return S(),D(`div`,{role:`switch`,"aria-checked":a,class:_([`${n}-switch`,this.themeClass,h&&`${n}-switch--icon`,a&&`${n}-switch--active`,r&&`${n}-switch--disabled`,this.round&&`${n}-switch--round`,this.loading&&`${n}-switch--loading`,this.pressed&&`${n}-switch--pressed`,this.rubberBand&&`${n}-switch--rubber-band`]),tabindex:this.mergedDisabled?void 0:0,style:v(this.cssVars),onClick:this.handleClick,onFocus:this.handleFocus,onBlur:this.handleBlur,onKeyup:this.handleKeyup,onKeydown:this.handleKeydown},[e(`div`,{class:_(`${n}-switch__rail`),"aria-hidden":`true`,style:v(o)},[l(()=>t(u,r=>t(d,t=>r||t?(S(),D(`div`,{key:4,"aria-hidden":!0,class:_(`${n}-switch__children-placeholder`)},[e(`div`,{class:_(`${n}-switch__rail-placeholder`)},[e(`div`,{class:_(`${n}-switch__button-placeholder`)},null,2),l(()=>r)],2),e(`div`,{class:_(`${n}-switch__rail-placeholder`)},[e(`div`,{class:_(`${n}-switch__button-placeholder`)},null,2),l(()=>t)],2)],2)):null))),e(`div`,{class:_(`${n}-switch__button`)},[l(()=>t(f,e=>t(p,r=>t(m,t=>(S(),C(x,null,{default:()=>this.loading?(S(),C(b,w({key:`loading`,clsPrefix:n,strokeWidth:20},this.spinProps),null,16,[`clsPrefix`])):this.checked&&(r||e)?(S(),D(`div`,{class:_(`${n}-switch__button-icon`),key:r?`checked-icon`:`icon`},[l(()=>r||e)],2)):!this.checked&&(t||e)?(S(),D(`div`,{class:_(`${n}-switch__button-icon`),key:t?`unchecked-icon`:`icon`},[l(()=>t||e)],2)):null},1024)))))),l(()=>t(u,e=>e&&(S(),D(`div`,{key:`checked`,class:_(`${n}-switch__checked`)},[l(()=>e)],2)))),l(()=>t(d,e=>e&&(S(),D(`div`,{key:`unchecked`,class:_(`${n}-switch__unchecked`)},[l(()=>e)],2))))],2)],6)],46,L)}});export{B as t};