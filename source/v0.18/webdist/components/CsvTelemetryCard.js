import {h,Fragment} from '../vendor/preact.mjs';
import { Component } from '../runtime.js';
import { ChevronDown, ChevronUp, CircleDot, Download, Flag, Square, Trash2, } from '../vendor/icons.js';
export class CsvTelemetryCard extends Component {
    state = { markerText: '', markerError: '', isLogExpanded: false };
    render() {
        const { isRecording, entries, statusMessage, onToggleRecording, onAddEventMarker, onExportCsv, onClearEntries, ready, count, hasFile } = this.props;
        const { markerText, markerError, isLogExpanded } = this.state;
        const setMarkerText = (v) => this.setState({ markerText: v });
        const setMarkerError = (v) => this.setState({ markerError: v });
        const setIsLogExpanded = (f) => this.setState({ isLogExpanded: f(isLogExpanded) });
        function handleSubmitMarker(e) {
            e.preventDefault();
            const trimmed = markerText.trim();
            if (!trimmed) {
                setMarkerError('Введите текст метки события');
                return;
            }
            setMarkerError('');
            onAddEventMarker(trimmed);
            setMarkerText('');
        }
        return (h("section", { "aria-label": "\u0417\u0430\u043F\u0438\u0441\u044C CSV \u0438 \u043C\u0435\u0442\u043A\u0430 \u0441\u043E\u0431\u044B\u0442\u0438\u044F", className: "rounded-xl border border-slate-200 dark:border-[#212C40] bg-white dark:bg-[#151D2C] p-3" },
            h("div", { className: "flex items-center justify-between gap-2 flex-wrap" },
                h("div", { className: "flex items-center gap-2" },
                    h("button", { type: "button", onClick: onToggleRecording, disabled: !ready && !isRecording, "aria-pressed": isRecording, className: `inline-flex items-center gap-1.5 h-7 px-3 rounded-lg text-xs font-semibold transition-colors whitespace-nowrap cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-500 ${isRecording
                            ? 'bg-[#3B82F6] hover:bg-[#2563EB] text-white'
                            : 'border border-slate-200 dark:border-[#2A374E] bg-slate-50 dark:bg-[#1B2537] hover:bg-slate-100 dark:hover:bg-[#233047] text-slate-800 dark:text-slate-100'}` },
                        isRecording ? (h(Square, { className: "w-3 h-3 fill-current shrink-0" })) : (h(CircleDot, { className: "w-3.5 h-3.5 text-[#3B82F6] shrink-0" })),
                        h("span", null, isRecording ? 'Остановить CSV' : 'Запись CSV')),
                    h("span", { "data-testid": "csv-entries-count", className: "font-mono-tabular text-xs text-slate-500 dark:text-slate-400 whitespace-nowrap" },
                        count,
                        " \u0437\u0430\u043F\u0438\u0441\u0435\u0439")),
                h("button", { type: "button", onClick: onExportCsv, disabled: !hasFile, className: "inline-flex items-center gap-1.5 h-7 px-3 rounded-lg border border-slate-200 dark:border-[#2A374E] bg-slate-50 dark:bg-[#1B2537] hover:bg-slate-100 dark:hover:bg-[#233047] disabled:opacity-45 text-xs font-medium text-slate-700 dark:text-slate-200 transition-colors whitespace-nowrap cursor-pointer disabled:cursor-not-allowed focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-500" },
                    h(Download, { className: "w-3.5 h-3.5 shrink-0" }),
                    h("span", null, "\u0421\u043A\u0430\u0447\u0430\u0442\u044C CSV"))),
            h("form", { onSubmit: handleSubmitMarker, className: "mt-2 flex items-center gap-2" },
                h("div", { className: "flex-1 min-w-0" },
                    h("label", { htmlFor: "event-marker-input", className: "sr-only" }, "\u041C\u0435\u0442\u043A\u0430 \u0441\u043E\u0431\u044B\u0442\u0438\u044F"),
                    h("input", { id: "event-marker-input", type: "text", value: markerText, onInput: (e) => {
                            setMarkerText(e.currentTarget.value);
                            if (markerError)
                                setMarkerError('');
                        }, placeholder: "\u041C\u0435\u0442\u043A\u0430 \u0441\u043E\u0431\u044B\u0442\u0438\u044F (\u043D\u0430\u043F\u0440. \u0410\u0442\u0430\u043A\u0430 \u043D\u0430 \u043F\u0435\u0440\u0435\u0432\u0430\u043B\u0435)", className: "w-full h-7 px-2.5 rounded-lg border border-slate-200 dark:border-[#232F46] bg-slate-50 dark:bg-[#0E1420] text-xs text-slate-900 dark:text-slate-100 placeholder:text-slate-400 dark:placeholder:text-slate-500 focus:outline-none focus:border-[#3B82F6]" })),
                h("button", { type: "submit", disabled: !isRecording, className: "inline-flex items-center gap-1.5 h-7 px-3 rounded-lg border border-slate-200 dark:border-[#2A374E] bg-slate-50 dark:bg-[#1B2537] hover:bg-slate-100 dark:hover:bg-[#233047] text-xs font-medium text-slate-700 dark:text-slate-200 transition-colors whitespace-nowrap shrink-0 cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-500" },
                    h(Flag, { className: "w-3.5 h-3.5 text-[#3B82F6] shrink-0" }),
                    h("span", null, "\u041C\u0435\u0442\u043A\u0430"))),
            markerError && (h("p", { role: "alert", className: "mt-1 text-[11px] text-red-600 dark:text-red-400" }, markerError)),
            h("div", { className: "mt-2 pt-2 border-t border-slate-100 dark:border-[#1E293B]" },
                h("div", { className: "flex items-center gap-2" },
                    h("div", { className: "flex-1 h-1.5 rounded-full bg-slate-100 dark:bg-[#0E1420] overflow-hidden border border-slate-200/70 dark:border-[#232F46]" },
                        h("div", { className: `h-full transition-all duration-200 ${isRecording ? 'bg-[#3B82F6] w-full' : entries.length > 0 ? 'bg-slate-400 dark:bg-slate-500 w-1/3' : 'w-0'}` })),
                    h("button", { type: "button", onClick: onClearEntries, disabled: entries.length === 0, "aria-label": "\u041E\u0447\u0438\u0441\u0442\u0438\u0442\u044C \u0436\u0443\u0440\u043D\u0430\u043B CSV", title: "\u041E\u0447\u0438\u0441\u0442\u0438\u0442\u044C \u0432\u0438\u0434\u0438\u043C\u044B\u0435 \u043C\u0435\u0442\u043A\u0438 (CSV \u043D\u0435 \u0443\u0434\u0430\u043B\u044F\u0435\u0442\u0441\u044F)", className: "inline-flex items-center justify-center w-6 h-6 rounded text-slate-400 hover:text-slate-700 dark:hover:text-slate-200 disabled:opacity-40 cursor-pointer disabled:cursor-not-allowed" },
                        h(Trash2, { className: "w-3.5 h-3.5" })),
                    h("button", { type: "button", onClick: () => setIsLogExpanded((v) => !v), "aria-expanded": isLogExpanded, "aria-label": isLogExpanded ? 'Свернуть журнал записей' : 'Развернуть журнал записей', title: isLogExpanded ? 'Свернуть журнал' : 'Показать записи', className: "inline-flex items-center justify-center w-6 h-6 rounded text-slate-400 hover:text-slate-700 dark:hover:text-slate-200 cursor-pointer" }, isLogExpanded ? (h(ChevronUp, { className: "w-3.5 h-3.5" })) : (h(ChevronDown, { className: "w-3.5 h-3.5" })))),
                h("div", { "data-testid": "status-log-line", className: "mt-1.5 px-2.5 py-1.5 rounded-md border border-slate-200 dark:border-[#232F46] bg-slate-50 dark:bg-[#0E1420] font-mono-tabular text-[11px] text-slate-600 dark:text-slate-300 truncate", title: statusMessage }, statusMessage),
                isLogExpanded && (h("div", { className: "mt-2 max-h-36 overflow-y-auto custom-scrollbar rounded-md border border-slate-200 dark:border-[#232F46] bg-slate-50 dark:bg-[#0E1420] divide-y divide-slate-200/70 dark:divide-[#1E293B]" }, entries.length === 0 ? (h("div", { className: "p-3 text-center text-[11px] text-slate-400" }, "\u0417\u0430\u043F\u0438\u0441\u0438 CSV \u043E\u0442\u0441\u0443\u0442\u0441\u0442\u0432\u0443\u044E\u0442. \u041D\u0430\u0436\u043C\u0438\u0442\u0435 \u00AB\u0417\u0430\u043F\u0438\u0441\u044C CSV\u00BB, \u0437\u0430\u0442\u0435\u043C \u0434\u043E\u0431\u0430\u0432\u044C\u0442\u0435 \u043C\u0435\u0442\u043A\u0443 \u0441\u043E\u0431\u044B\u0442\u0438\u044F.")) : (entries.slice(0, 20).map((entry) => (h("div", { key: entry.id, className: "px-2.5 py-1.5 flex items-center justify-between gap-2 text-[11px] font-mono-tabular" },
                    h("div", { className: "min-w-0 truncate" },
                        h("span", { className: "text-slate-400 dark:text-slate-500" }, entry.timestamp),
                        h("span", { className: "mx-1.5 text-slate-300 dark:text-slate-600" }, "\u00B7"),
                        h("span", { className: "text-slate-700 dark:text-slate-200" }, entry.eventMarker || entry.entryType)),
                    h("div", { className: "shrink-0 text-slate-500 dark:text-slate-400" },
                        "\u00D7",
                        entry.multiplier.toFixed(2)))))))))));
    }
}
