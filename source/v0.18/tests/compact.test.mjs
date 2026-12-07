import test from 'node:test';
import assert from 'node:assert/strict';
const messages=[];
globalThis.window={chrome:{webview:{postMessage:m=>messages.push(m),addEventListener(){}}},__desktopTheme:'dark'};
globalThis.document={addEventListener(){},querySelector(selector){return {getBoundingClientRect(){return {height:selector==='.desktop-titlebar'?48:50}}}}};
const {default:App,compactStatus}=await import('../webdist/App.js');
const {WindowTitleBar}=await import('../webdist/components/WindowTitleBar.js');
const live={connected:true,ready:true,mode:'Режим: Pro Cyclist · шоссе',armed:true,active:7,directFull:true,top:true,settings:{finish:6,intermediate:6,full:true},orders:[],events:[]};
const nodes=(v)=>Array.isArray(v)?v.flatMap(nodes):v&&typeof v==='object'?[v,...nodes(v.props?.children)]:[];
const find=(v,p)=>nodes(v).find(p);
test('status reflects observed patch, not a selected checkbox',()=>{
 assert.equal(compactStatus(live,'').mod,'Вся дистанция: вкл');
 assert.equal(compactStatus({...live,directFull:false,armed:false,active:6},'').mod,'Следование: штатно');
 assert.equal(compactStatus({...live,directFull:false,active:6},'').mod,'Ожидание калибровки');
 assert.equal(compactStatus({...live,directFull:false,active:24,settings:{finish:24,intermediate:12}},'').mod,'Следование: ×4,00 / ×2,00');
 assert.equal(compactStatus({...live,uncertain:true},'').tone,'warn');
 assert.equal(compactStatus({...live,connected:false},'').mod,'');
 assert.equal(compactStatus(live,'Offline').connection,'Нет связи с ядром');
});
test('six visible dot elements and compact title control',()=>{
 const title=WindowTitleBar({theme:'dark',compact:true,alwaysOnTop:true});
 assert.equal(nodes(title).filter(n=>n.type==='i').length,6);
 assert.ok(find(title,n=>n.props?.['aria-label']==='Развернуть окно'));
});
test('collapse expands without game API calls; updates native layout',()=>{
 const app=new App();app.state={...app.state,live};
 app.setState=(p,cb)=>{app.state={...app.state,...p};cb?.()};
 app.action=()=>assert.fail('collapse/expand must not change game state');
 let tree=app.render();find(tree,n=>n.type===WindowTitleBar).props.onMinimize();
 assert.equal(app.state.compact,true);assert.equal(messages.at(-1),'layout:1:100');
 tree=app.render();assert.ok(find(tree,n=>n.props?.className==='mini-expand'));
 assert.equal(find(tree,n=>n.props?.className==='dev-toggle'),undefined);
 find(tree,n=>n.props?.className==='mini-expand').props.onClick();
 assert.equal(app.state.compact,false);assert.equal(messages.at(-1),'layout:0:100');
 assert.ok(find(app.render(),n=>n.props?.className==='dev-toggle'));
});
test('without pin, minimize retains taskbar behavior',()=>{
 const app=new App();app.state={...app.state,live:{...live,top:false}};let called;
 app.action=v=>called=v;find(app.render(),n=>n.type===WindowTitleBar).props.onMinimize();
 assert.equal(called,'minimize');assert.equal(app.state.compact,false);
});
test('saved compact mode restored on startup',()=>{
 window.__desktopCompact=true;assert.equal(new App().state.compact,true);window.__desktopCompact=false;
});
