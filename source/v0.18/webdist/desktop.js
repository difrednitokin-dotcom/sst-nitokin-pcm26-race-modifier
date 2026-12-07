const bridge = window.chrome?.webview;
export const desktop = {
    send(action) { bridge?.postMessage(action); },
    theme() { return window.__desktopTheme === 'light' ? 'light' : 'dark'; }
};
// The branded header owns dragging, not the embedded page or its buttons.
document.addEventListener('mousedown', (e) => {
    const el = e.target;
    if (e.button === 0 && el?.closest('.desktop-titlebar') && !el.closest('button,input,a,[role="switch"]')) {
        e.preventDefault();
        desktop.send('drag');
    }
});
let toastTimer;
bridge?.addEventListener('message', (e) => {
    if (typeof e.data !== 'string')
        return;
    let toast = document.getElementById('desktop-toast');
    if (!toast) {
        toast = document.createElement('div');
        toast.id = 'desktop-toast';
        toast.setAttribute('role', 'status');
        document.body.append(toast);
    }
    toast.textContent = e.data;
    toast.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { if (toast)
        toast.hidden = true; }, 8000);
});
let pending = null;
export function confirmApply() {
    if (pending)
        return pending;
    pending = new Promise((resolve) => {
        const dialog = document.createElement('dialog');
        dialog.className = 'desktop-dialog';
        const heading = document.createElement('h2');
        heading.textContent = 'Применить модификацию?';
        const text = document.createElement('p');
        text.textContent = 'Только одиночная шоссейная гонка. Поставьте игру на паузу. Изменение общих проверок действует на всех гонщиков.';
        const actions = document.createElement('div');
        actions.className = 'desktop-dialog-actions';
        const cancel = document.createElement('button');
        cancel.type = 'button';
        cancel.textContent = 'Отмена';
        const apply = document.createElement('button');
        apply.type = 'button';
        apply.className = 'primary';
        apply.textContent = 'Применить';
        const finish = (ok) => { dialog.close(); dialog.remove(); pending = null; resolve(ok); };
        cancel.addEventListener('click', () => finish(false));
        apply.addEventListener('click', () => finish(true));
        dialog.addEventListener('cancel', e => { e.preventDefault(); finish(false); });
        actions.append(cancel, apply);
        dialog.append(heading, text, actions);
        document.body.append(dialog);
        dialog.showModal();
        cancel.focus();
    });
    return pending;
}
