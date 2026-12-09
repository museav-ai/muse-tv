import{$t as e,Bn as t,Dt as n,En as r,H as i,Jt as a,Mt as o,Ot as s,U as c,bn as l,cn as u,en as d,in as f,jt as p,q as m,qt as h,sn as g}from"./_plugin-vue_export-helper-dIZRH3SI.js";import{a as _,t as v}from"./replaceable-8Q823-do.js";function y(){return u()!==null}var b=typeof window<`u`;function x(e,t=!0,n=[]){return e.forEach(e=>{if(e!==null){if(typeof e!=`object`){(typeof e==`string`||typeof e==`number`)&&n.push(f(String(e)));return}if(Array.isArray(e)){x(e,t,n);return}if(e.type===a){if(e.children===null)return;Array.isArray(e.children)&&x(e.children,t,n)}else{if(e.type===h&&t)return;n.push(e)}}}),n}var S=v(`close`,()=>(()=>{let t=i(`6b30a2290cd08d4`);return t[0]||=e(`svg`,{viewBox:`0 0 12 12`,version:`1.1`,xmlns:`http://www.w3.org/2000/svg`,"aria-hidden":!0},[e(`g`,{stroke:`none`,"stroke-width":`1`,fill:`none`,"fill-rule":`evenodd`},[e(`g`,{fill:`currentColor`,"fill-rule":`nonzero`},[e(`path`,{d:`M2.08859116,2.2156945 L2.14644661,2.14644661 C2.32001296,1.97288026 2.58943736,1.95359511 2.7843055,2.08859116 L2.85355339,2.14644661 L6,5.293 L9.14644661,2.14644661 C9.34170876,1.95118446 9.65829124,1.95118446 9.85355339,2.14644661 C10.0488155,2.34170876 10.0488155,2.65829124 9.85355339,2.85355339 L6.707,6 L9.85355339,9.14644661 C10.0271197,9.32001296 10.0464049,9.58943736 9.91140884,9.7843055 L9.85355339,9.85355339 C9.67998704,10.0271197 9.41056264,10.0464049 9.2156945,9.91140884 L9.14644661,9.85355339 L6,6.707 L2.85355339,9.85355339 C2.65829124,10.0488155 2.34170876,10.0488155 2.14644661,9.85355339 C1.95118446,9.65829124 1.95118446,9.34170876 2.14644661,9.14644661 L5.293,6 L2.14644661,2.85355339 C1.97288026,2.67998704 1.95359511,2.41056264 2.08859116,2.2156945 L2.14644661,2.14644661 L2.08859116,2.2156945 Z`})])])],-1)})()),C=s(`base-close`,`
 display: flex;
 align-items: center;
 justify-content: center;
 cursor: pointer;
 background-color: transparent;
 color: var(--n-close-icon-color);
 border-radius: var(--n-close-border-radius);
 height: var(--n-close-size);
 width: var(--n-close-size);
 font-size: var(--n-close-icon-size);
 outline: none;
 border: none;
 position: relative;
 padding: 0;
`,[p(`absolute`,`
 height: var(--n-close-icon-size);
 width: var(--n-close-icon-size);
 `),n(`&::before`,`
 content: "";
 position: absolute;
 width: var(--n-close-size);
 height: var(--n-close-size);
 left: 50%;
 top: 50%;
 transform: translateY(-50%) translateX(-50%);
 transition: inherit;
 border-radius: inherit;
 `),o(`disabled`,[n(`&:hover`,`
 color: var(--n-close-icon-color-hover);
 `),n(`&:hover::before`,`
 background-color: var(--n-close-color-hover);
 `),n(`&:focus::before`,`
 background-color: var(--n-close-color-hover);
 `),n(`&:active`,`
 color: var(--n-close-icon-color-pressed);
 `),n(`&:active::before`,`
 background-color: var(--n-close-color-pressed);
 `)]),p(`disabled`,`
 cursor: not-allowed;
 color: var(--n-close-icon-color-disabled);
 background-color: transparent;
 `),p(`round`,[n(`&::before`,`
 border-radius: 50%;
 `)])]),w=g({name:`BaseClose`,props:{isButtonTag:{type:Boolean,default:!0},clsPrefix:{type:String,required:!0},disabled:{type:Boolean,default:void 0},focusable:{type:Boolean,default:!0},round:Boolean,onClick:Function,absolute:Boolean},setup(e){return m(`-base-close`,C,t(e,`clsPrefix`)),()=>{let{clsPrefix:t,disabled:n,absolute:a,round:o,isButtonTag:s}=e,u=s?`button`:`div`;return(()=>{let f=i(`b5bdc9fe09f5ae00`);return l(),d(u,{type:s?`button`:void 0,tabindex:n||!e.focusable?-1:0,"aria-disabled":n,"aria-label":`close`,role:s?void 0:`button`,disabled:n,class:c([`${t}-base-close`,a&&`${t}-base-close--absolute`,n&&`${t}-base-close--disabled`,o&&`${t}-base-close--round`]),onMousedown:f[0]||=t=>{e.focusable||t.preventDefault()},onClick:e.onClick},{default:r(()=>[(l(),d(_,{clsPrefix:t},{default:()=>(l(),d(S))},1032,[`clsPrefix`]))]),_:2},1032,[`type`,`tabindex`,`aria-disabled`,`role`,`disabled`,`class`,`onClick`])})()}}});function T(e,...t){return typeof e==`function`?e(...t):typeof e==`string`?f(e):typeof e==`number`?f(String(e)):null}export{b as a,y as i,w as n,x as r,T as t};