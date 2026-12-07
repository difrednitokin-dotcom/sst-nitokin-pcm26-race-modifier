import {h,Fragment} from './vendor/preact.mjs';
import { render } from './runtime.js';
import App from './App.js';
render(h(App, null), document.getElementById('root'));
