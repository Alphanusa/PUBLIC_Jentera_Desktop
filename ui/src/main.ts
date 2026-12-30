import { mount } from 'svelte';
import '#web/app.css';
import './bar.css';
import App from './App.svelte';

export default mount(App, { target: document.getElementById('app')! });
