import {h,Fragment} from './vendor/preact.mjs';
import {Component} from './runtime.js';
import {desktop,confirmApply} from './desktop.js';
import {ConnectionCard} from './components/ConnectionCard.js';
import {CsvTelemetryCard} from './components/CsvTelemetryCard.js';
import {WindowTitleBar} from './components/WindowTitleBar.js';
import {ListChecks,Flag,ChevronDown,ChevronUp,Check,RotateCcw} from './vendor/icons.js';
export function compactStatus(live,error){
 if(error)return {connection:"Нет связи с ядром",mode:"",mod:"Проверьте состояние",tone:"warn"};
 if(live.uncertain)return {connection:live.connected?"Игра подключена":"Игра не подключена",mode:"",mod:"Проверьте патч",tone:"warn"};
 if(!live.connected)return {connection:"Игра не подключена",mode:"",mod:"",tone:"idle"};
 const mode=(live.mode||"—").replace(/^Режим:\s*/,"").replace(/ · шоссе$/," ").trim();
 let mod="Следование: штатно";
 if(live.directFull)mod="Вся дистанция: вкл";
 else if(live.armed&&live.active!==6){const a=live.settings||stock;mod=`Следование: ×${fmt(a.finish)} / ×${fmt(a.intermediate)}`;}
 else if(live.armed)mod="Ожидание калибровки";
 return {connection:"Игра подключена",mode,mod,tone:"ok"};
}
const stock={finish:6,intermediate:6,full:false};
const empty={connected:false,ready:false,armed:false,uncertain:false,orders:[],events:[],active:6,mode:'—',status:'Ожидание игры…',checks:'—',settings:stock};
const saved=()=>{try{const x=window.__desktopSettings||JSON.parse(localStorage.getItem('pcm26-race-settings-v12')||'null');if(x&&Number.isInteger(x.finish)&&x.finish>=6&&x.finish<=60&&Number.isInteger(x.intermediate)&&x.intermediate>=6&&x.intermediate<=60)return {...x,full:!!x.full};}catch{}return {...stock}};
const fmt=n=>(n/6).toFixed(2).replace('.',',');
const card='rounded-xl border border-slate-200 dark:border-[#212C40] bg-white dark:bg-[#151D2C] p-3';
const muted='text-[11px] text-slate-500 dark:text-slate-400';
const text='text-xs text-slate-700 dark:text-slate-200';
function Range({name,value,low,high,disabled,onChange}){
 const factor=value/6;
 const km=n=>(n*factor).toFixed(1).replace('.',',');
 const estimate=low>0?(Math.abs(high-low)<.05?`≈ ${km(low)} км`:`≈ ${km(low)}–${km(high)} км`):'Расчёт после загрузки точки';
 return h('div',{className:'distance-range'},h('div',{className:'range-heading'},h('span',{className:'font-medium'},name),h('span',{className:'range-estimate'},estimate),h('strong',{className:'range-value'},`×${fmt(value)}`)),h('input',{type:'range',min:6,max:60,step:1,value,disabled,'aria-label':name,onInput:e=>onChange(Number(e.currentTarget.value)),style:{'--range-fill':`${(value-6)/54*100}%`}}),h('div',{className:'range-marks'},...['×1','×4','×7','×10'].map(n=>h('span',{key:n},n))));
}
export default class App extends Component{
 state={theme:desktop.theme(),live:empty,settings:saved(),dev:false,compact:window.__desktopCompact===true,followOnly:true,busy:false,error:''};
 polling=false; timer;
 componentDidMount(){document.documentElement.classList.toggle('dark',this.state.theme==='dark');this.refresh();this.timer=setInterval(()=>this.refresh(),1000);this.resizeObserver=new ResizeObserver(()=>this.resize());this.resizeObserver.observe(document.querySelector('.desktop-inner'));this.resizeObserver.observe(document.querySelector('.desktop-titlebar'));this.resize();}
 componentWillUnmount(){clearInterval(this.timer);this.resizeObserver?.disconnect();}
 resize(){const inner=document.querySelector('.desktop-inner'),title=document.querySelector('.desktop-titlebar');if(inner&&title){let n=Math.ceil(inner.getBoundingClientRect().height+title.getBoundingClientRect().height+2);const layout=(this.state.compact?'1':'0')+':'+n;if(layout!==this.lastLayout){this.lastLayout=layout;desktop.send('layout:'+layout);}}}
 async refresh(){if(this.polling||this.state.busy)return;this.polling=true;try{const r=await fetch('./api/state',{cache:'no-store'});if(!r.ok)throw Error();this.setState({live:await r.json(),error:''});}catch{this.setState({error:'Нет связи с ядром. Не применяйте изменения.',live:empty});}finally{this.polling=false;}}
 change(patch){const settings={...this.state.settings,...patch};this.setState({settings});desktop.send('settings:'+JSON.stringify(settings));try{localStorage.setItem('pcm26-race-settings-v12',JSON.stringify(settings));}catch{}}
 async action(action,label=''){if(this.state.busy)return;this.setState({busy:true});try{const r=await fetch('./api/action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({action,label,settings:this.state.settings})});if(!r.ok)throw Error();const live=await r.json();if(action==='reset'&&!live.uncertain)this.change(stock);this.setState({live,error:''});}catch{this.setState({error:'Нет ответа ядра. Проверьте состояние игры.'});}finally{this.setState({busy:false});}}
 render(){const {theme,live,settings,dev,compact,followOnly,busy,error}=this.state;
 const mini=compactStatus(live,error);
 const toggleCompact=()=>this.setState({compact:!compact},()=>this.resize());
 const actual=live.settings||stock; const same=actual.finish===settings.finish&&actual.intermediate===settings.intermediate&&actual.full===settings.full;
 const modified=settings.full||settings.finish!==6||settings.intermediate!==6;
 const ready=live.ready&&!live.uncertain&&!busy;
 const apply=async()=>{if(!live.armed&&!(await confirmApply()))return;this.action('apply');};
 const orders=(live.orders||[]).filter(r=>!followOnly||r.current===10);
 const game={status:live.connected?'connected':'disconnected',gameTitle:'PCM 26',gameVersion:live.connected?'DLL совместима':'—',processName:live.pid?'PID '+live.pid:'—',dllName:live.dll||'—',gameMode:live.ready?'race_3d':'waiting',stageLabel:(live.mode||'—').replace(/^Режим:\s*/,'')};
 const toggleTheme=()=>{const t=theme==='dark'?'light':'dark';desktop.send('theme:'+t);document.documentElement.classList.toggle('dark',t==='dark');this.setState({theme:t});};
 return h('div',{className:'desktop-shell w-full'},h('main',{className:'desktop-window w-full rounded-2xl border border-[#DCE3EE] dark:border-[#1E293B] bg-[#F7F9FC] dark:bg-[#101622]'+(compact?' compact-window':'')},
 h(WindowTitleBar,{theme,onToggleTheme:toggleTheme,alwaysOnTop:live.top,onToggleAlwaysOnTop:()=>this.action('top'),compact,onMinimize:()=>compact||live.top?toggleCompact():this.action('minimize'),onClose:()=>desktop.send('close')}),
 h('div',{className:'desktop-content'},h('div',{className:'desktop-inner'+(compact?' mini-inner':' p-3 space-y-2')},
 compact?h('div',{className:'mini-row'},h('div',{className:'mini-info',role:'status'},h('div',{className:'mini-connection '+mini.tone},h('span',{className:'mini-dot'}),mini.connection,live.recording&&h('span',{className:'mini-rec'},'· CSV')), (mini.mode||mini.mod)&&h('div',{className:'mini-details',title:[mini.mode,mini.mod].filter(Boolean).join(' · ')},[mini.mode,mini.mod].filter(Boolean).join(' · '))),h('button',{type:'button',className:'mini-expand',onClick:toggleCompact},'Развернуть')):h(Fragment,null,
 h(ConnectionCard,{session:game,alwaysOnTop:live.top,onToggleConnect:()=>this.action('connect'),onRefresh:()=>this.action('refresh')}),
 h('section',{className:card},h('div',{className:'range-heading'},h('h2',{className:'text-[13px] font-semibold flex items-center gap-2'},h(Flag,{className:'w-4 h-4 text-[#3B82F6]'}),'Дистанция следования'),h('span',{className:muted},live.armed?(live.active!==6?'Активно':'Ожидание калибровки'):'Штатно')),
 h(Range,{name:'Основной финиш',value:settings.finish,low:live.previewFinish||0,high:live.previewFinishHigh||0,disabled:settings.full,onChange:v=>this.change({finish:v})}),
 h(Range,{name:'Промежуточные точки',value:settings.intermediate,low:live.previewIntermediate||0,high:live.previewIntermediateHigh||0,disabled:settings.full,onChange:v=>this.change({intermediate:v})}),
 h('label',{className:'full-toggle'},h('input',{type:'checkbox',checked:settings.full,onChange:e=>this.change({full:e.currentTarget.checked})}),h('span',null,'Вся дистанция'),h('small',null,'Эксперимент')),
 h('p',{className:muted},settings.full?'Допуск следования независимо от типа действующей точки. Эксперимент для всех гонщиков.':'Оценка до соответствующей точки, не до финиша. Автокалибровка при смене точки.'),
 h('div',{className:'grid grid-cols-2 gap-2 mt-2.5'},h('button',{className:'race-primary',disabled:!ready||(!modified&&!live.armed)||(live.armed&&same),onClick:apply},h(Check,{className:'w-3.5 h-3.5'}),live.armed?'Обновить':'Применить'),h('button',{className:'race-secondary',disabled:busy||(!live.armed&&live.active===6&&!live.uncertain&&!modified),onClick:()=>this.action('reset')},h(RotateCcw,{className:'w-3.5 h-3.5'}),'Сбросить'))),
 h('div',{className:'compact-status '+muted,role:'status'},error||live.status),
 h('section',{className:card},h('button',{className:'dev-toggle',type:'button','aria-expanded':dev,onClick:()=>this.setState({dev:!dev})},h(ListChecks,{className:'w-4 h-4 text-[#3B82F6]'}),h('span',null,'Для разработчиков'),h('span',{className:muted},live.recording?'● CSV':'Диагностика'),h(dev?ChevronUp:ChevronDown,{className:'w-4 h-4'})),
 dev&&h('div',{className:'mt-2 space-y-2'},h('div',{className:muted},'Профиль DLL: '+(live.profile||'—')+' · '+(live.dll||'—')),h('div',{className:muted},live.checks),h('div',{className:muted},live.diagnostic),h('div',{className:muted},live.calibrationDetail||''),h('label',{className:text},h('input',{type:'checkbox',checked:followOnly,onChange:e=>this.setState({followOnly:e.currentTarget.checked})}),' Только приказ следования (10)'),h('div',{className:'dev-orders'},h('table',{className:'w-full text-left text-[11px]'},h('thead',null,h('tr',null,...['ID / индекс','Приказ / буд.','Цель','Ветка'].map(t=>h('th',{className:'p-2',key:t},t)))),h('tbody',null,orders.map(r=>h('tr',{key:r.index},h('td',{className:'p-2'},`${r.id} / ${r.index}`),h('td',{className:'p-2'},r.error?'—':`${r.current} / ${r.future}`),h('td',{className:'p-2'},r.error?'—':r.target),h('td',{className:'p-2'},r.error?'Ошибка':r.branch))))),!orders.length&&h('p',{className:'p-2 '+muted},'Нет приказов по фильтру')),
 h(CsvTelemetryCard,{isRecording:live.recording,ready:live.ready,entries:(live.events||[]).map(e=>({...e,desiredDistanceKm:0})),count:live.logCount||0,hasFile:!!live.logPath,statusMessage:live.recordStatus||live.status,onToggleRecording:()=>this.action('record'),onAddEventMarker:s=>this.action('mark',s),onExportCsv:()=>desktop.send('export'),onClearEntries:()=>this.action('clear')}))),
 h('footer',{className:'race-footer'},'PCM 26 RACE MODIFIER · v0.18 · SST Ξ NITOKIN'))))));
 }
}
