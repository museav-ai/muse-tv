import{$t as e,A as t,At as n,Bn as r,Cn as i,Dt as a,En as o,F as s,Gn as c,H as l,I as u,In as d,Jt as f,K as p,Mt as m,N as h,Nt as g,Ot as _,Q as v,Qt as y,S as b,Sn as x,T as S,U as C,Un as w,Wn as T,X as E,an as D,bn as O,c as k,dn as A,en as j,f as ee,in as M,j as N,jt as P,n as F,nn as I,rn as te,sn as L,t as R,tn as z,vn as B,xn as V,yn as ne}from"./_plugin-vue_export-helper-dIZRH3SI.js";import{i as H}from"./replaceable-8Q823-do.js";import{r as U}from"./render-CdcsWpzb.js";import{t as W}from"./get-slot-6kXJmSMP.js";import{a as re,i as G,n as K,u as q}from"./index-CP70PA_L.js";var J=_(`radio`,`
 line-height: var(--n-label-line-height);
 outline: none;
 position: relative;
 user-select: none;
 -webkit-user-select: none;
 display: inline-flex;
 align-items: flex-start;
 flex-wrap: nowrap;
 font-size: var(--n-font-size);
 word-break: break-word;
`,[P(`checked`,[n(`dot`,`
 background-color: var(--n-color-active);
 `)]),n(`dot-wrapper`,`
 position: relative;
 flex-shrink: 0;
 flex-grow: 0;
 width: var(--n-radio-size);
 `),_(`radio-input`,`
 position: absolute;
 border: 0;
 width: 0;
 height: 0;
 opacity: 0;
 margin: 0;
 `),n(`dot`,`
 position: absolute;
 top: 50%;
 left: 0;
 transform: translateY(-50%);
 height: var(--n-radio-size);
 width: var(--n-radio-size);
 background: var(--n-color);
 box-shadow: var(--n-box-shadow);
 border-radius: 50%;
 transition:
 background-color .3s var(--n-bezier),
 box-shadow .3s var(--n-bezier);
 `,[a(`&::before`,`
 content: "";
 opacity: 0;
 position: absolute;
 left: 4px;
 top: 4px;
 height: calc(100% - 8px);
 width: calc(100% - 8px);
 border-radius: 50%;
 transform: scale(.8);
 background: var(--n-dot-color-active);
 transition: 
 opacity .3s var(--n-bezier),
 background-color .3s var(--n-bezier),
 transform .3s var(--n-bezier);
 `),P(`checked`,{boxShadow:`var(--n-box-shadow-active)`},[a(`&::before`,`
 opacity: 1;
 transform: scale(1);
 `)])]),n(`label`,`
 color: var(--n-text-color);
 padding: var(--n-label-padding);
 font-weight: var(--n-label-font-weight);
 display: inline-block;
 transition: color .3s var(--n-bezier);
 `),m(`disabled`,`
 cursor: pointer;
 `,[a(`&:hover`,[n(`dot`,{boxShadow:`var(--n-box-shadow-hover)`})]),P(`focus`,[a(`&:not(:active)`,[n(`dot`,{boxShadow:`var(--n-box-shadow-focus)`})])])]),P(`disabled`,`
 cursor: not-allowed;
 `,[n(`dot`,{boxShadow:`var(--n-box-shadow-disabled)`,backgroundColor:`var(--n-color-disabled)`},[a(`&::before`,{backgroundColor:`var(--n-dot-color-disabled)`}),P(`checked`,`
 opacity: 1;
 `)]),n(`label`,{color:`var(--n-text-color-disabled)`}),_(`radio-input`,`
 cursor: not-allowed;
 `)])]),Y={name:String,value:{type:[String,Number,Boolean],default:`on`},checked:{type:Boolean,default:void 0},defaultChecked:Boolean,disabled:{type:Boolean,default:void 0},label:String,size:String,onUpdateChecked:[Function,Array],"onUpdate:checked":[Function,Array],checkedValue:{type:Boolean,default:void 0}},X=v(`n-radio-group`);function Z(e){let t=A(X,null),{mergedClsPrefixRef:n,mergedComponentPropsRef:i}=E(e),a=b(e,{mergedSize(n){let{size:r}=e;if(r!==void 0)return r;if(t){let{mergedSizeRef:{value:e}}=t;if(e!==void 0)return e}return n?n.mergedSize.value:i?.value?.Radio?.size||`medium`},mergedDisabled(n){return!!(e.disabled||t?.disabledRef.value||n?.disabled.value)}}),{mergedSizeRef:o,mergedDisabledRef:s}=a,c=d(null),l=d(null),u=d(e.defaultChecked),f=r(e,`checked`),p=H(f,u),m=h(()=>t?t.valueRef.value===e.value:p.value),g=h(()=>{let{name:n}=e;if(n!==void 0)return n;if(t)return t.nameRef.value}),_=d(!1);function v(){if(t){let{doUpdateValue:n}=t,{value:r}=e;N(n,r)}else{let{onUpdateChecked:t,"onUpdate:checked":n}=e,{nTriggerFormInput:r,nTriggerFormChange:i}=a;t&&N(t,!0),n&&N(n,!0),r(),i(),u.value=!0}}function y(){s.value||m.value||v()}function x(){y(),c.value&&(c.value.checked=m.value)}function S(){_.value=!1}function C(){_.value=!0}return{mergedClsPrefix:t?t.mergedClsPrefixRef:n,inputRef:c,labelRef:l,mergedName:g,mergedDisabled:s,renderSafeChecked:m,focus:_,mergedSize:o,handleRadioInputChange:x,handleRadioInputBlur:S,handleRadioInputFocus:C}}var ie=[`value`,`name`,`checked`,`disabled`,`onChange`,`onFocus`,`onBlur`],ae={...s.props,...Y},oe=L({name:`Radio`,props:ae,setup(e){let t=Z(e),n=s(`Radio`,`-radio`,J,q,e,t.mergedClsPrefix),r=y(()=>{let{mergedSize:{value:e}}=t,{common:{cubicBezierEaseInOut:r},self:{boxShadow:i,boxShadowActive:a,boxShadowDisabled:o,boxShadowFocus:s,boxShadowHover:c,color:l,colorDisabled:u,colorActive:d,textColor:f,textColorDisabled:p,dotColorActive:m,dotColorDisabled:h,labelPadding:_,labelLineHeight:v,labelFontWeight:y,[g(`fontSize`,e)]:b,[g(`radioSize`,e)]:x}}=n.value;return{"--n-bezier":r,"--n-label-line-height":v,"--n-label-font-weight":y,"--n-box-shadow":i,"--n-box-shadow-active":a,"--n-box-shadow-disabled":o,"--n-box-shadow-focus":s,"--n-box-shadow-hover":c,"--n-color":l,"--n-color-active":d,"--n-color-disabled":u,"--n-dot-color-active":m,"--n-dot-color-disabled":h,"--n-font-size":b,"--n-radio-size":x,"--n-text-color":f,"--n-text-color-disabled":p,"--n-label-padding":_}}),{inlineThemeDisabled:i,mergedClsPrefixRef:a,mergedRtlRef:o}=E(e),c=S(`Radio`,o,a),l=i?u(`radio`,y(()=>t.mergedSize.value[0]),r,e):void 0;return Object.assign(t,{rtlEnabled:c,cssVars:i?void 0:r,themeClass:l?.themeClass,onRender:l?.onRender})},render(){let{$slots:n,mergedClsPrefix:r,onRender:i,label:a}=this;return i?.(),(()=>{let i=l(`f8c6901d8cd45c02`);return O(),I(`label`,{class:C([`${r}-radio`,this.themeClass,this.rtlEnabled&&`${r}-radio--rtl`,this.mergedDisabled&&`${r}-radio--disabled`,this.renderSafeChecked&&`${r}-radio--checked`,this.focus&&`${r}-radio--focus`]),style:T(this.cssVars)},[e(`div`,{class:C(`${r}-radio__dot-wrapper`)},[i[0]||=p(`\xA0`,-1),e(`div`,{class:C([`${r}-radio__dot`,this.renderSafeChecked&&`${r}-radio__dot--checked`])},null,2),e(`input`,{ref:`inputRef`,type:`radio`,class:C(`${r}-radio-input`),value:this.value,name:this.mergedName,checked:this.renderSafeChecked,disabled:this.mergedDisabled,onChange:this.handleRadioInputChange,onFocus:this.handleRadioInputFocus,onBlur:this.handleRadioInputBlur},null,42,ie)],2),p(()=>t(n.default,e=>!e&&!a?null:(O(),I(`div`,{ref:`labelRef`,class:C(`${r}-radio__label`)},[p(()=>e||a)],2))))],6)})()}}),se=[`value`,`name`,`checked`,`disabled`,`onChange`,`onFocus`,`onBlur`],ce=L({name:`RadioButton`,props:Y,setup:Z,render(){let{mergedClsPrefix:n}=this;return O(),I(`label`,{class:C([`${n}-radio-button`,this.mergedDisabled&&`${n}-radio-button--disabled`,this.renderSafeChecked&&`${n}-radio-button--checked`,this.focus&&[`${n}-radio-button--focus`]])},[e(`input`,{ref:`inputRef`,type:`radio`,class:C(`${n}-radio-input`),value:this.value,name:this.mergedName,checked:this.renderSafeChecked,disabled:this.mergedDisabled,onChange:this.handleRadioInputChange,onFocus:this.handleRadioInputFocus,onBlur:this.handleRadioInputBlur},null,42,se),e(`div`,{class:C(`${n}-radio-button__state-border`)},null,2),p(()=>t(this.$slots.default,e=>!e&&!this.label?null:(O(),I(`div`,{ref:`labelRef`,class:C(`${n}-radio__label`)},[p(()=>e||this.label)],2))))],2)}}),le=_(`radio-group`,`
 display: inline-block;
 font-size: var(--n-font-size);
`,[n(`splitor`,`
 display: inline-block;
 vertical-align: bottom;
 width: 1px;
 transition:
 background-color .3s var(--n-bezier),
 opacity .3s var(--n-bezier);
 background: var(--n-button-border-color);
 `,[P(`checked`,{backgroundColor:`var(--n-button-border-color-active)`}),P(`disabled`,{opacity:`var(--n-opacity-disabled)`})]),P(`button-group`,`
 white-space: nowrap;
 height: var(--n-height);
 line-height: var(--n-height);
 `,[_(`radio-button`,{height:`var(--n-height)`,lineHeight:`var(--n-height)`}),n(`splitor`,{height:`var(--n-height)`})]),_(`radio-button`,`
 vertical-align: bottom;
 outline: none;
 position: relative;
 user-select: none;
 -webkit-user-select: none;
 display: inline-block;
 box-sizing: border-box;
 padding-left: 14px;
 padding-right: 14px;
 white-space: nowrap;
 transition:
 background-color .3s var(--n-bezier),
 opacity .3s var(--n-bezier),
 border-color .3s var(--n-bezier),
 color .3s var(--n-bezier);
 background: var(--n-button-color);
 color: var(--n-button-text-color);
 border-top: 1px solid var(--n-button-border-color);
 border-bottom: 1px solid var(--n-button-border-color);
 `,[_(`radio-input`,`
 pointer-events: none;
 position: absolute;
 border: 0;
 border-radius: inherit;
 left: 0;
 right: 0;
 top: 0;
 bottom: 0;
 opacity: 0;
 z-index: 1;
 `),n(`state-border`,`
 z-index: 1;
 pointer-events: none;
 position: absolute;
 box-shadow: var(--n-button-box-shadow);
 transition: box-shadow .3s var(--n-bezier);
 left: -1px;
 bottom: -1px;
 right: -1px;
 top: -1px;
 `),a(`&:first-child`,`
 border-top-left-radius: var(--n-button-border-radius);
 border-bottom-left-radius: var(--n-button-border-radius);
 border-left: 1px solid var(--n-button-border-color);
 `,[n(`state-border`,`
 border-top-left-radius: var(--n-button-border-radius);
 border-bottom-left-radius: var(--n-button-border-radius);
 `)]),a(`&:last-child`,`
 border-top-right-radius: var(--n-button-border-radius);
 border-bottom-right-radius: var(--n-button-border-radius);
 border-right: 1px solid var(--n-button-border-color);
 `,[n(`state-border`,`
 border-top-right-radius: var(--n-button-border-radius);
 border-bottom-right-radius: var(--n-button-border-radius);
 `)]),m(`disabled`,`
 cursor: pointer;
 `,[a(`&:hover`,[n(`state-border`,`
 transition: box-shadow .3s var(--n-bezier);
 box-shadow: var(--n-button-box-shadow-hover);
 `),m(`checked`,{color:`var(--n-button-text-color-hover)`})]),P(`focus`,[a(`&:not(:active)`,[n(`state-border`,{boxShadow:`var(--n-button-box-shadow-focus)`})])])]),P(`checked`,`
 background: var(--n-button-color-active);
 color: var(--n-button-text-color-active);
 border-color: var(--n-button-border-color-active);
 `),P(`disabled`,`
 cursor: not-allowed;
 opacity: var(--n-opacity-disabled);
 `)])]),ue=[`onFocusin`,`onFocusout`];function de(e,t,n){let r=[],i=!1;for(let a=0;a<e.length;++a){let o=e[a],s=o.type?.name;s===`RadioButton`&&(i=!0);let c=o.props;if(s!==`RadioButton`){r.push(o);continue}if(a===0)r.push(o);else{let e=r[r.length-1].props,i=t===e.value,a=e.disabled,s=t===c.value,l=c.disabled,u=(i?2:0)+ +!a,d=(s?2:0)+ +!l,f={[`${n}-radio-group__splitor--disabled`]:a,[`${n}-radio-group__splitor--checked`]:i},p={[`${n}-radio-group__splitor--disabled`]:l,[`${n}-radio-group__splitor--checked`]:s},m=u<d?p:f;r.push((O(),I(`div`,{key:1,class:C([`${n}-radio-group__splitor`,m])},null,2)),o)}}return{children:r,isButtonGroup:i}}var fe={...s.props,name:String,options:Array,labelField:{type:String,default:`label`},valueField:{type:String,default:`value`},value:[String,Number,Boolean],defaultValue:{type:[String,Number,Boolean],default:null},size:String,disabled:{type:Boolean,default:void 0},"onUpdate:value":[Function,Array],onUpdateValue:[Function,Array]},pe=L({name:`RadioGroup`,props:fe,setup(e){let t=d(null),{mergedSizeRef:n,mergedDisabledRef:i,nTriggerFormChange:a,nTriggerFormInput:o,nTriggerFormBlur:c,nTriggerFormFocus:l}=b(e),{mergedClsPrefixRef:f,inlineThemeDisabled:p,mergedRtlRef:m}=E(e),h=s(`Radio`,`-radio-group`,le,q,e,f),_=d(e.defaultValue),v=r(e,`value`),x=H(v,_);function C(t){let{onUpdateValue:n,"onUpdate:value":r}=e;n&&N(n,t),r&&N(r,t),_.value=t,a(),o()}function w(e){let{value:n}=t;n&&(n.contains(e.relatedTarget)||l())}function T(e){let{value:n}=t;n&&(n.contains(e.relatedTarget)||c())}V(X,{mergedClsPrefixRef:f,nameRef:r(e,`name`),valueRef:x,disabledRef:i,mergedSizeRef:n,doUpdateValue:C});let D=S(`Radio`,m,f),O=y(()=>{let{value:e}=n,{common:{cubicBezierEaseInOut:t},self:{buttonBorderColor:r,buttonBorderColorActive:i,buttonBorderRadius:a,buttonBoxShadow:o,buttonBoxShadowFocus:s,buttonBoxShadowHover:c,buttonColor:l,buttonColorActive:u,buttonTextColor:d,buttonTextColorActive:f,buttonTextColorHover:p,opacityDisabled:m,[g(`buttonHeight`,e)]:_,[g(`fontSize`,e)]:v}}=h.value;return{"--n-font-size":v,"--n-bezier":t,"--n-button-border-color":r,"--n-button-border-color-active":i,"--n-button-border-radius":a,"--n-button-box-shadow":o,"--n-button-box-shadow-focus":s,"--n-button-box-shadow-hover":c,"--n-button-color":l,"--n-button-color-active":u,"--n-button-text-color":d,"--n-button-text-color-hover":p,"--n-button-text-color-active":f,"--n-height":_,"--n-opacity-disabled":m}}),k=p?u(`radio-group`,y(()=>n.value[0]),O,e):void 0;return{selfElRef:t,rtlEnabled:D,mergedClsPrefix:f,mergedValue:x,handleFocusout:T,handleFocusin:w,cssVars:p?void 0:O,themeClass:k?.themeClass,onRender:k?.onRender}},render(){let{mergedValue:e,mergedClsPrefix:t,handleFocusin:n,handleFocusout:r}=this,{options:i,labelField:a,valueField:o}=this.$props,{children:s,isButtonGroup:c}=de(i?i.map(e=>{let t=e[o];return O(),j(oe,{key:typeof t==`boolean`?`__n_${t}`:t,value:t,disabled:e.disabled,label:e[a]},null,8,[`value`,`disabled`,`label`])}):U(W(this)),e,t);return this.onRender?.(),O(),I(`div`,{onFocusin:n,onFocusout:r,ref:`selfElRef`,class:C([`${t}-radio-group`,this.rtlEnabled&&`${t}-radio-group--rtl`,this.themeClass,c&&`${t}-radio-group--button-group`]),style:T(this.cssVars)},[p(()=>s)],46,ue)}}),me=[`aria-label`],he={viewBox:`0 0 24 24`,"aria-hidden":`true`},ge={key:0},_e={key:1},ve={key:2},ye={key:3},be=R(L({__name:`PlatformMark`,props:{platform:{},size:{}},setup(t){let n={qishui:`汽水音乐`,netease:`网易云音乐`,tencent:`QQ音乐`},r=t,i=y(()=>r.size||`md`),a=y(()=>n[r.platform]||r.platform);return(n,r)=>(O(),I(`span`,{class:w([`plat-mark`,[`is-${t.platform}`,`sz-${i.value}`]]),role:`img`,"aria-label":a.value},[(O(),I(`svg`,he,[t.platform===`qishui`?(O(),I(`g`,ge,[...r[0]||=[e(`circle`,{cx:`12`,cy:`12`,r:`12`,fill:`currentColor`},null,-1),e(`path`,{d:`M12 4.8s-5.2 6.4-5.2 9.6a5.2 5.2 0 1 0 10.4 0C17.2 11.2 12 4.8 12 4.8z`,fill:`#041918`},null,-1),e(`path`,{d:`M10.4 13.1c.5-1.6 2.1-3.2 2.1-3.2`,fill:`none`,stroke:`#9ff8f0`,"stroke-width":`1.3`,"stroke-linecap":`round`},null,-1)]])):t.platform===`netease`?(O(),I(`g`,_e,[...r[1]||=[e(`circle`,{cx:`12`,cy:`12`,r:`12`,fill:`currentColor`},null,-1),e(`path`,{d:`M7.2 13.6c0-2 1.6-3.4 3.4-3.4.4 0 .8.1 1.1.2.5-1.3 1.8-2.2 3.3-2.2 1.9 0 3.4 1.5 3.4 3.3 0 .2 0 .4-.1.6 1.2.4 2 1.5 2 2.8 0 1.6-1.3 3-3 3H8.8c-1.6 0-2.8-1.3-2.8-2.9 0-.6.2-1.2.5-1.6z`,fill:`#fff`},null,-1),e(`path`,{d:`M13.2 10.2v5.1a1.5 1.5 0 1 1-1.1-1.45V11.6l3.4-.7v1.35`,fill:`none`,stroke:`#EC4141`,"stroke-width":`1.15`,"stroke-linecap":`round`,"stroke-linejoin":`round`},null,-1)]])):t.platform===`tencent`?(O(),I(`g`,ve,[...r[2]||=[e(`circle`,{cx:`12`,cy:`12`,r:`12`,fill:`currentColor`},null,-1),e(`path`,{d:`M10.2 8.2v6.05a1.7 1.7 0 1 1-1.25-1.64V9.35l6.1-1.25v5.95A1.7 1.7 0 1 1 13.8 12.4V8.55l-3.6.75z`,fill:`#fff`},null,-1)]])):(O(),I(`g`,ye,[...r[3]||=[e(`circle`,{cx:`12`,cy:`12`,r:`12`,fill:`currentColor`},null,-1),e(`path`,{d:`M9 17.2V8.4l8-1.4v8.4`,fill:`none`,stroke:`#fff`,"stroke-width":`1.5`},null,-1),e(`circle`,{cx:`8.2`,cy:`17.2`,r:`1.7`,fill:`#fff`},null,-1),e(`circle`,{cx:`15.8`,cy:`15.4`,r:`1.7`,fill:`#fff`},null,-1)]]))]))],10,me))}}),[[`__scopeId`,`data-v-6670cafe`]]),xe=[`aria-label`],Se={class:`warn-icon`,"aria-hidden":`true`},Ce={class:`warn-content`},we={class:`warn-title`},Te={key:0,class:`warn-hint`},Ee={key:0,class:`warn-action`},De=R({__name:`WarnBanner`,props:{type:{type:String,default:`info`},title:{type:String,required:!0},hint:{type:String,default:``},action:{type:Boolean,default:!1}},setup(t){let n=t,r={warn:`⚠️`,error:`❌`,info:`ℹ️`,success:`✅`},a=y(()=>r[n.type]||r.info);return(n,r)=>(O(),I(`div`,{class:w([`warn-banner`,`type-${t.type}`]),role:`status`,"aria-label":t.title},[e(`span`,Se,c(a.value),1),e(`div`,Ce,[e(`div`,we,c(t.title),1),t.hint?(O(),I(`div`,Te,c(t.hint),1)):z(``,!0),i(n.$slots,`default`,{},void 0,!0)]),t.action?(O(),I(`div`,Ee,[i(n.$slots,`action`,{},void 0,!0)])):z(``,!0)],10,xe))}},[[`__scopeId`,`data-v-408c391a`]]),Oe={class:`tab-content-container`},ke={class:`kpi-row`},Ae={class:`kpi kpi-cost`},je={class:`kpi-value`},Me={class:`kpi-sub`},Ne={class:`kpi kpi-saved`},Pe={class:`kpi-value`},Fe={class:`kpi-sub`},Ie={class:`kpi`},Le={class:`kpi-value`},Re={class:`kpi-sub`},ze={class:`kpi-value kpi-value-sm`},Be={class:`kpi-sub`},Ve={class:`pane-body`},He={class:`card`},Ue={class:`section-title`},We={class:`card`},Ge={class:`section-title`},Ke={key:0,class:`empty`},qe={key:1,class:`prov-list`},Je={class:`prov-head`},Ye={class:`prov-name`},Xe={class:`prov-bar`},Ze={class:`prov-meta`},Qe={class:`err-text`},$e={class:`ok-text`},et={class:`est-tag`},tt={class:`card`},nt={class:`section-title`},rt={key:0,class:`title-hint`},it={key:0,class:`empty`},at={key:1,class:`table-scroll`},ot={class:`cost-table`},st=[`title`],ct={key:0,class:`plat-none`},lt={key:1,class:`plat-cell`},ut=[`title`],dt={key:0},ft={class:`num strong`},pt={class:`num`},mt={class:`num`},ht={class:`num`},gt={class:`pane-body`},_t={class:`card`},vt={class:`section-title`},yt={class:`check-grid`},bt={class:`check-head`},xt={class:`check-detail`},St={class:`card`},Ct={class:`section-title`},wt={key:0,class:`empty`},Tt={key:1,class:`table-scroll`},Et={class:`cost-table`},Dt={class:`mono`},Q={class:`num`},Ot={class:`num`},kt={class:`pane-body`},At={class:`card`},jt={class:`section-title`},Mt={key:0,class:`empty`},Nt={key:1,class:`log-list`},Pt={class:`log-ts`},Ft={class:`log-event`},It={class:`log-rest`},$=30,Lt=R(L({__name:`OpsTab`,setup(t){let n=d(`business`),r=d(null),i=d(null),a=d(null),s=d([]),l=d(``),u={ok:`一切正常`,degraded:`能用，有隐患`,down:`有项目坏了`,unknown:`检查中`},p={database:`台账数据库`,data_dir:`数据目录可写`,disk:`磁盘空间`,tts_models:`TTS 模型`,task_queue:`任务队列`},m=e=>(e??0).toFixed(2),h=e=>e===null?`—`:`${e.toFixed(2)}x`,g=e=>e===null?``:e>=1?`ok-text`:e>0?`warn-text`:`err-text`,_={qishui:`汽水`,netease:`网易云`,tencent:`QQ音乐`},v=e=>_[e]||e,b=e=>{if(!e.cost_cny)return`—`;let t=e.release_platform||`netease`,n=e.breakeven_plays[t]||e.breakeven_plays.netease;if(!n)return`—`;if(e.plays===null)return`需 ${n.toLocaleString()} 次`;let r=n-e.plays;return r<=0?`已回本`:`还差 ${r.toLocaleString()} 次`},S=y(()=>(r.value?.summary.by_provider||[]).reduce((e,t)=>e+t.n,0)),C=y(()=>(r.value?.summary.by_provider||[]).reduce((e,t)=>e+(t.market_cny||0),0)),E=y(()=>{let e=i.value?.uptime_s??0;return e<60?`${e} 秒`:e<3600?`${Math.floor(e/60)} 分钟`:`${Math.floor(e/3600)} 小时 ${Math.floor(e%3600/60)} 分`}),A=y(()=>{let e=r.value?.covered||0;return e?(r.value?.summary.total_cny||0)/e:0}),N=e=>r.value?.pricing.providers[e]?.label||e,P=e=>(e.credits||0)>0?`（照样扣了积分）`:`（未产生消耗，多半是上游不可用）`,L=e=>{let t=r.value?.pricing.providers[e.provider]?.unit||``;return t===`seconds`?`${Math.round(e.qty)} 秒音频`:t===`credits`&&e.credits?`${Math.round(e.credits)} 积分`:`${Math.round(e.qty)} 次`},R=e=>{let t=Math.max(...(r.value?.summary.by_provider||[]).map(e=>e.cost_cny||0),1e-4);return`${Math.max(2,(e||0)/t*100)}%`},V=e=>e.ok?e.warn?`is-warn`:`is-ok`:`is-bad`,H=e=>Object.entries(e).filter(([e])=>![`ts`,`level`,`event`].includes(e)).map(([e,t])=>`${e}=${typeof t==`object`?JSON.stringify(t):t}`).join(`  `),U=async()=>{try{s.value=(await F.logs({limit:150,level:l.value})).logs}catch(e){window.$message?.error(await k(e))}},W=async()=>{let[e,t]=await Promise.allSettled([F.health(),F.metrics()]);e.status===`fulfilled`&&(i.value=e.value),t.status===`fulfilled`&&(a.value=t.value)},q=async()=>{try{r.value=await F.economics($)}catch{}},J=()=>{W(),q(),U()},Y=0,X=0,Z=()=>{document.hidden||J()};return B(()=>{J(),Y=window.setInterval(()=>{document.hidden||W()},15e3),X=window.setInterval(()=>{document.hidden||q()},6e4),document.addEventListener(`visibilitychange`,Z)}),ne(()=>{clearInterval(Y),clearInterval(X),document.removeEventListener(`visibilitychange`,Z)}),(t,d)=>{let _=re,y=ee,k=ce,F=pe,B=G;return O(),I(`div`,Oe,[e(`section`,ke,[e(`div`,Ae,[e(`div`,{class:`kpi-label`},`近 `+c($)+` 天开销`),e(`div`,je,`¥`+c(m(r.value?.summary.total_cny)),1),e(`div`,Me,[M(c(r.value?.summary.by_provider.length||0)+` 个上游 · `+c(S.value)+` 次调用 `,1),(r.value?.summary.estimated_cny||0)>0?(O(),I(f,{key:0},[M(` · 含 ¥`+c(m(r.value?.summary.estimated_cny))+` 估算 `,1)],64)):z(``,!0)])]),e(`div`,Ne,[d[2]||=e(`div`,{class:`kpi-label`},`本地跑省下`,-1),e(`div`,Pe,`¥`+c(m(r.value?.summary.saved_cny)),1),e(`div`,Fe,`同样的量走商业 API 要 ¥`+c(m(C.value)),1)]),e(`div`,Ie,[d[3]||=e(`div`,{class:`kpi-label`},`单曲均价`,-1),e(`div`,Le,`¥`+c(m(A.value)),1),e(`div`,Re,c(r.value?.covered||0)+` 首计过量 `,1)]),d[6]||=te(`<div class="kpi kpi-moved" data-v-abd9f7c3><div class="kpi-label" data-v-abd9f7c3>收益 / 回本</div><div class="kpi-value kpi-value-sm" data-v-abd9f7c3>在发行台</div><div class="kpi-sub" data-v-abd9f7c3> 上架后的播放与收益归 suno-publisher —— 见 <a href="http://127.0.0.1:8867" target="_blank" rel="noopener" data-v-abd9f7c3>发行台</a></div></div>`,1),e(`div`,{class:w([`kpi`,`kpi-health-${i.value?.status||`unknown`}`])},[d[5]||=e(`div`,{class:`kpi-label`},`系统状态`,-1),e(`div`,ze,[d[4]||=e(`span`,{class:`dot`},null,-1),M(c(u[i.value?.status||`unknown`]),1)]),e(`div`,Be,`已运行 `+c(E.value),1)],2)]),r.value&&r.value.covered<r.value.total_tracks?(O(),j(De,{key:0,type:`info`,title:`${r.value.total_tracks} 首作品里有 ${r.value.total_tracks-r.value.covered} 首没有成本数据`,hint:`那是接入计量之前做的（多数是从平台同步回来的历史作品）。它们显示 ¥0 是「没记账」，不是「没花钱」—— 之后新做的作品会自动计入。`},null,8,[`title`])):z(``,!0),D(B,{value:n.value,"onUpdate:value":d[1]||=e=>n.value=e,type:`line`,animated:``,class:`ops-tabs`},{default:o(()=>[D(_,{name:`business`,tab:`这门生意`},{default:o(()=>[e(`div`,Ve,[e(`section`,He,[e(`div`,Ue,[D(K,{name:`trend-up`,size:`sm`}),d[7]||=e(`span`,null,`赚回来多少`,-1),d[8]||=e(`span`,{class:`title-hint`},`已移至发行台`,-1)]),d[9]||=e(`p`,{class:`foot-note`},[M(` 上架之后的播放量、收益、千播单价与回本测算，现在都在 `),e(`a`,{href:`http://127.0.0.1:8867`,target:`_blank`,rel:`noopener`},`suno-publisher 发行台`),M(` 的「收益」页。 `)],-1),d[10]||=e(`p`,{class:`foot-note`},[e(`b`,null,`为什么搬走：`),M(`算「回本」要拿平台报的收益配这里的生成成本。收益的 输入在发行侧的仓里（上架台账与平台账号），放在这里就得跨进程取数 —— 那边没起时，连本仓完全自有的成本都会一起看不了。 现在各算各的：成本在这里，收益在那边，回本结论只在那边产生。 `)],-1)]),e(`section`,We,[e(`div`,Ge,[D(K,{name:`wallet`,size:`sm`}),d[11]||=e(`span`,null,`钱花在哪`,-1),e(`span`,{class:`title-hint`},`近 `+c($)+` 天`)]),r.value?.summary.by_provider.length?(O(),I(`div`,qe,[(O(!0),I(f,null,x(r.value.summary.by_provider,t=>(O(),I(`div`,{key:t.provider,class:`prov-row`},[e(`div`,Je,[e(`span`,Ye,c(N(t.provider)),1),e(`span`,{class:w([`prov-cost`,{free:!t.cost_cny}])},c(t.cost_cny?`¥${m(t.cost_cny)}`:`免费`),3)]),e(`div`,Xe,[e(`div`,{class:`prov-bar-fill`,style:T({width:R(t.cost_cny)})},null,4)]),e(`div`,Ze,[M(c(t.n)+` 次 · `+c(L(t))+` `,1),t.failed?(O(),I(f,{key:0},[d[12]||=M(` · `,-1),e(`span`,Qe,c(t.failed)+` 次失败`+c(P(t)),1)],64)):z(``,!0),t.saved_cny>0?(O(),I(f,{key:1},[d[13]||=M(` · `,-1),e(`span`,$e,`省下 ¥`+c(m(t.saved_cny)),1)],64)):z(``,!0),(t.estimated_cny||0)>0?(O(),I(f,{key:2},[d[14]||=M(` · `,-1),e(`span`,et,`¥`+c(m(t.estimated_cny))+` 为回填估算`,1)],64)):z(``,!0)])]))),128))])):(O(),I(`div`,Ke,` 还没有计量数据。生成一首歌或合成一段语音之后，这里就有数了。 `))]),e(`section`,tt,[e(`div`,nt,[D(K,{name:`trend-up`,size:`sm`}),d[15]||=e(`span`,null,`每首歌：花了多少 · 赚回多少 · 回本没有`,-1),r.value?(O(),I(`span`,rt,c(r.value.revenue_covered)+` 首有单曲收入数据 `,1)):z(``,!0)]),r.value?.tracks.length?(O(),I(`div`,at,[e(`table`,ot,[d[16]||=e(`thead`,null,[e(`tr`,null,[e(`th`,null,`作品`),e(`th`,null,`发布平台`),e(`th`,{class:`num`},`成本`),e(`th`,{class:`num`},`近 30 日播放`),e(`th`,{class:`num`},`折算收益`),e(`th`,{class:`num`},`ROI`),e(`th`,{class:`num`},`回本还差`)])],-1),e(`tbody`,null,[(O(!0),I(f,null,x(r.value.tracks,t=>(O(),I(`tr`,{key:t.track_id},[e(`td`,{class:`ttl`,title:t.track_id},c(t.release_title||t.title),9,st),e(`td`,null,[(t.platforms||[]).length?(O(),I(`span`,lt,[(O(!0),I(f,null,x(t.platforms,e=>(O(),I(`span`,{key:e.platform+e.status,class:`plat-chip`,title:e.title||t.title},[D(be,{platform:e.platform,size:`sm`},null,8,[`platform`]),M(` `+c(v(e.platform))+` `,1),t.release_platform===e.platform?(O(),I(`em`,dt,`独家`)):z(``,!0)],8,ut))),128))])):(O(),I(`span`,ct,`未发行`))]),e(`td`,ft,c(t.cost_cny?`¥${m(t.cost_cny)}`:`—`),1),e(`td`,pt,c(t.plays===null?`—`:t.plays.toLocaleString()),1),e(`td`,mt,c(t.earned_cny===null?`—`:`¥${m(t.earned_cny)}`),1),e(`td`,{class:w([`num`,g(t.roi)])},c(h(t.roi)),3),e(`td`,ht,c(b(t)),1)]))),128))])])])):(O(),I(`div`,it,` 还没有作品的成本记录。 `)),d[17]||=e(`p`,{class:`foot-note`},[e(`b`,null,`播放量`),M(`是网易云音乐人后台的近 30 日数据（公开 API 给不了 —— `),e(`code`,null,`playedNum`),M(` 恒为 0）。跑 suno-publisher 从平台后台同步（那边才有上架台账）。 `),e(`br`),e(`b`,null,`折算收益`),M(` = 播放量 × 实测千播单价（账号总收益 ÷ 账号总播放）。 后台没有单曲收益列，所以这是`),e(`b`,null,`折算值不是平台实付`),M(` —— 网易云按播放计费、同账号各曲单价基本相同，折算站得住，但别当成对账依据。 `),e(`br`),M(` 「—」表示没有数据，不是 0。两者含义完全不同：前者是还没抓，后者是真的没播。 `)],-1)])])]),_:1}),D(_,{name:`system`,tab:`系统健康`},{default:o(()=>[e(`div`,gt,[e(`section`,_t,[e(`div`,vt,[D(K,{name:`pulse`,size:`sm`}),d[19]||=e(`span`,null,`体检项`,-1),D(y,{onClick:J},{default:o(()=>[D(K,{name:`refresh`,size:`sm`}),d[18]||=M(` 刷新 `,-1)]),_:1})]),e(`div`,yt,[(O(!0),I(f,null,x(i.value?.checks||{},(t,n)=>(O(),I(`div`,{key:n,class:w([`check`,V(t)])},[e(`div`,bt,[D(K,{name:t.ok?t.warn?`warning`:`check`:`close`,size:`sm`},null,8,[`name`]),e(`span`,null,c(p[String(n)]||n),1)]),e(`div`,xt,c(t.detail),1)],2))),128))])]),e(`section`,St,[e(`div`,Ct,[D(K,{name:`clock`,size:`sm`}),d[20]||=e(`span`,null,`接口性能`,-1),d[21]||=e(`span`,{class:`title-hint`},`P95 是「最慢的那 5% 有多慢」，比平均值更能反映卡顿`,-1)]),a.value?.routes.length?(O(),I(`div`,Tt,[e(`table`,Et,[d[22]||=e(`thead`,null,[e(`tr`,null,[e(`th`,null,`端点`),e(`th`,{class:`num`},`调用`),e(`th`,{class:`num`},`错误率`),e(`th`,{class:`num`},`P50`),e(`th`,{class:`num`},`P95`)])],-1),e(`tbody`,null,[(O(!0),I(f,null,x(a.value.routes,t=>(O(),I(`tr`,{key:t.key},[e(`td`,Dt,c(t.key),1),e(`td`,Q,c(t.n),1),e(`td`,{class:w([`num`,{"err-text":t.error_rate>0}])},c((t.error_rate*100).toFixed(1))+`% `,3),e(`td`,Ot,c(t.p50_ms)+`ms`,1),e(`td`,{class:w([`num`,{"warn-text":t.p95_ms>2e3}])},c(t.p95_ms)+`ms`,3)]))),128))])])])):(O(),I(`div`,wt,`进程刚起，还没有请求样本。`))])])]),_:1}),D(_,{name:`logs`,tab:`运行日志`},{default:o(()=>[e(`div`,kt,[e(`section`,At,[e(`div`,jt,[D(K,{name:`layers`,size:`sm`}),d[23]||=e(`span`,null,`最近事件`,-1),D(F,{value:l.value,"onUpdate:value":[d[0]||=e=>l.value=e,U],size:`small`},{default:o(()=>[D(k,{value:``,label:`全部`}),D(k,{value:`warn`,label:`警告`}),D(k,{value:`error`,label:`错误`})]),_:1},8,[`value`])]),s.value.length?(O(),I(`div`,Nt,[(O(!0),I(f,null,x(s.value,(t,n)=>(O(),I(`div`,{key:n,class:w([`log-row`,`lv-${t.level}`])},[e(`span`,Pt,c(t.ts.slice(11)),1),e(`span`,Ft,c(t.event),1),e(`span`,It,c(H(t)),1)],2))),128))])):(O(),I(`div`,Mt,` 这个级别下没有日志 —— 对错误级别来说，空的是好事。 `)),d[24]||=e(`p`,{class:`foot-note`},` 只记失败和超过 3 秒的慢请求 —— 全量记的话一天几万行， 真正要找的那条反而被淹掉。量的信息在「接口性能」里。日志保留 14 天。 `,-1)])])]),_:1})]),_:1},8,[`value`])])}}}),[[`__scopeId`,`data-v-abd9f7c3`]]);export{Lt as default};