import {h,Fragment} from '../vendor/preact.mjs';
import { Cpu, Plug, PlugZap, RefreshCw } from '../vendor/icons.js';
export function ConnectionCard({ session, alwaysOnTop, onToggleConnect, onRefresh, onChangeGameMode, }) {
    const isConnected = session.status === 'connected';
    const isConnecting = session.status === 'connecting';
    const statusText = isConnected
        ? 'Игра подключена'
        : isConnecting
            ? 'Поиск процесса...'
            : 'Игра не подключена';
    const statusColorClass = isConnected
        ? 'text-emerald-600 dark:text-emerald-400'
        : isConnecting
            ? 'text-amber-600 dark:text-amber-400'
            : 'text-slate-500 dark:text-slate-400';
    return (h("section", { "aria-label": "\u0421\u0442\u0430\u0442\u0443\u0441 \u043F\u043E\u0434\u043A\u043B\u044E\u0447\u0435\u043D\u0438\u044F \u043A \u0438\u0433\u0440\u0435", className: "rounded-xl border border-slate-200 dark:border-[#212C40] bg-white dark:bg-[#151D2C] p-3" },
        h("div", { className: "flex items-center justify-between gap-2.5" },
            h("div", { className: "flex items-center gap-2 min-w-0 flex-wrap" },
                h("span", { className: "inline-flex items-center gap-1.5 text-[13px] font-semibold text-slate-900 dark:text-slate-100 whitespace-nowrap" },
                    h(Cpu, { className: "w-4 h-4 text-slate-400 dark:text-slate-500 shrink-0" }),
                    h("span", null, "PCM 26")),
                h("span", { className: "text-slate-300 dark:text-slate-600", "aria-hidden": "true" }, "\u00B7"),
                h("span", { className: `inline-flex items-center gap-1.5 text-xs font-medium whitespace-nowrap ${statusColorClass}` },
                    isConnected ? (h(PlugZap, { className: "w-3.5 h-3.5 shrink-0" })) : (h(Plug, { className: "w-3.5 h-3.5 shrink-0" })),
                    h("span", null, statusText))),
            h("div", { className: "flex items-center gap-1.5 shrink-0" },
                h("button", { type: "button", onClick: onRefresh, disabled: isConnecting, "aria-label": "\u041E\u0431\u043D\u043E\u0432\u0438\u0442\u044C \u0441\u0442\u0430\u0442\u0443\u0441 \u043F\u043E\u0434\u043A\u043B\u044E\u0447\u0435\u043D\u0438\u044F", title: "\u041E\u0431\u043D\u043E\u0432\u0438\u0442\u044C \u0441\u0442\u0430\u0442\u0443\u0441 \u043F\u0440\u043E\u0446\u0435\u0441\u0441\u0430", className: "inline-flex items-center justify-center w-7 h-7 rounded-lg border border-slate-200 dark:border-[#2A374E] bg-slate-50 dark:bg-[#1B2537] text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-[#233047] disabled:opacity-50 transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-500" },
                    h(RefreshCw, { className: `w-3.5 h-3.5 ${isConnecting ? 'animate-spin' : ''}` })),
                h("button", { type: "button", onClick: onToggleConnect, disabled: isConnecting, className: `h-7 px-3 rounded-lg text-xs font-semibold transition-colors whitespace-nowrap shrink-0 cursor-pointer disabled:opacity-60 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-500 ${isConnected
                        ? 'border border-slate-200 dark:border-[#2A374E] bg-slate-100 dark:bg-[#1B2537] text-slate-700 dark:text-slate-200 hover:bg-slate-200/80 dark:hover:bg-[#233047]'
                        : 'bg-[#3B82F6] hover:bg-[#2563EB] text-white'}` }, isConnected ? 'Отключить' : isConnecting ? 'Подключение...' : 'Подключить'))),
        h("div", { className: "mt-2.5 pt-2 border-t border-slate-100 dark:border-[#1E293B] flex items-center justify-between gap-2 flex-wrap" },
            h("div", { className: "flex items-center gap-1.5 text-xs text-slate-500 dark:text-slate-400 whitespace-nowrap" },
                h("span", null, "Совместимость:"),
                h("span", { className: "font-mono-tabular font-medium text-slate-800 dark:text-slate-200" }, isConnected ? session.gameVersion : '—'),
                h("span", { className: "text-slate-300 dark:text-slate-600 hidden sm:inline", "aria-hidden": "true" }, "\u00B7"),
                h("span", { className: "font-mono-tabular text-[11px] text-slate-400 dark:text-slate-500 hidden sm:inline" }, isConnected ? session.processName : 'PCM*.exe')),
            h("div", { className: "flex items-center gap-1.5 text-xs" },
                h("label", { htmlFor: "game-mode-select", className: "text-slate-500 dark:text-slate-400 shrink-0" }, "\u0420\u0435\u0436\u0438\u043C:"),
                h("span", { className: "text-xs font-medium text-slate-800 dark:text-slate-200" }, isConnected ? session.stageLabel : '—'))),
        h("div", { className: "mt-1.5 flex items-center justify-between text-[11px] text-slate-500 dark:text-slate-400" },
            h("span", { className: "truncate" }, isConnected ? 'Одиночная игра' : 'Ожидание запущенного процесса PCM 26'),
            h("span", { className: "font-mono-tabular shrink-0 ml-2" }, alwaysOnTop ? 'Поверх окон: Вкл' : 'Обычное окно'))));
}
