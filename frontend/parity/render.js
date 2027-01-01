import { markup } from './page.js'
const flavour = location.pathname.includes('toolkit') ? 'toolkit' : 'flowline'
document.getElementById('root').innerHTML = markup(flavour)
