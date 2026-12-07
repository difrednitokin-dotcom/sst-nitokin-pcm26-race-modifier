import {h,Fragment} from '../vendor/preact.mjs';
import { Minus, Moon, Pin, Sun, X, Square } from '../vendor/icons.js';
export function WindowTitleBar({ theme, onToggleTheme, alwaysOnTop, onToggleAlwaysOnTop, onMinimize, onClose, compact, }) {
    const isDark = theme === 'dark';
    return (h("header", { className: "flex items-center justify-between gap-3 px-4 py-2.5 border-b border-slate-200 dark:border-[#1E293B] select-none desktop-titlebar" },
        h("div", { className: "flex items-center gap-2 min-w-0" },
            h("span", { className: "drag-grip", title: "Перетащить окно", "aria-hidden": "true" }, ...Array.from({length:6},(_,i)=>h("i",{key:i}))),
            h("span", { className: "text-[13px] font-semibold tracking-[0.16em] text-slate-900 dark:text-slate-100 whitespace-nowrap truncate" }, "SST \u039E NITOKIN")),
        h("div", { className: "flex items-center gap-2 shrink-0" },
            h("button", { type: "button", onClick: onToggleAlwaysOnTop, "aria-pressed": alwaysOnTop, "aria-label": "\u0420\u0435\u0436\u0438\u043C \u043F\u043E\u0432\u0435\u0440\u0445 \u0432\u0441\u0435\u0445 \u043E\u043A\u043E\u043D", title: alwaysOnTop ? 'Поверх всех окон: включено' : 'Поверх всех окон: выключено', className: `inline-flex items-center gap-1.5 h-7 px-2 rounded-md border text-xs font-medium transition-colors whitespace-nowrap shrink-0 cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-500 ${alwaysOnTop
                    ? 'bg-blue-50 dark:bg-blue-500/15 border-blue-300 dark:border-blue-500/40 text-blue-600 dark:text-blue-400'
                    : 'bg-transparent border-transparent text-slate-500 dark:text-slate-400 hover:bg-slate-200/60 dark:hover:bg-slate-800 hover:text-slate-800 dark:hover:text-slate-200'}` },
                h(Pin, { className: `w-3.5 h-3.5 shrink-0 ${alwaysOnTop ? 'rotate-0' : 'rotate-45'} transition-transform duration-150` }),
                h("span", { className: "pin-label" }, "\u041F\u043E\u0432\u0435\u0440\u0445 \u043E\u043A\u043E\u043D")),
            h("button", { type: "button", onClick: onToggleTheme, role: "switch", "aria-checked": isDark, "aria-label": isDark ? 'Переключить на светлую тему' : 'Переключить на тёмную тему', title: isDark ? 'Светлая тема' : 'Тёмная тема', className: "relative inline-flex items-center justify-between w-[52px] h-[26px] p-[3px] rounded-full border border-slate-300 dark:border-[#2A374E] bg-slate-100 dark:bg-[#0B101B] transition-colors cursor-pointer shrink-0 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-500" },
                h("span", { className: `relative z-10 flex items-center justify-center w-5 h-5 rounded-full transition-colors ${!isDark
                        ? 'bg-white text-amber-500 border border-slate-200'
                        : 'text-slate-500'}` },
                    h(Sun, { className: "w-3 h-3" })),
                h("span", { className: `relative z-10 flex items-center justify-center w-5 h-5 rounded-full transition-colors ${isDark
                        ? 'bg-[#3B82F6] text-white'
                        : 'text-slate-400'}` },
                    h(Moon, { className: "w-3 h-3" }))),
            h("div", { className: "flex items-center gap-0.5 ml-0.5" },
                h("button", { type: "button", onClick: onMinimize, "aria-label": compact ? "Развернуть окно" : "Свернуть окно", title: compact ? "Развернуть окно" : alwaysOnTop ? "Компактный режим" : "Свернуть в панель задач", className: "inline-flex items-center justify-center w-7 h-7 rounded-md text-slate-500 dark:text-slate-400 hover:bg-slate-200/70 dark:hover:bg-slate-800 hover:text-slate-900 dark:hover:text-slate-100 transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-500" },
                    h(compact ? Square : Minus, { className: "w-3.5 h-3.5" })),
                h("button", { type: "button", onClick: onClose, "aria-label": "\u0417\u0430\u043A\u0440\u044B\u0442\u044C \u043E\u043A\u043D\u043E", title: "\u0417\u0430\u043A\u0440\u044B\u0442\u044C", className: "inline-flex items-center justify-center w-7 h-7 rounded-md text-slate-500 dark:text-slate-400 hover:bg-red-500/15 hover:text-red-600 dark:hover:text-red-400 transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-500" },
                    h(X, { className: "w-3.5 h-3.5" }))))));
}
