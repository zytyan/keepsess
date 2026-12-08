'use strict';
const LIGHT_TERMINAL_THEME={background:'#ffffff',foreground:'#0f172a',cursor:'#0284c7',selectionBackground:'#bae6fd',black:'#334155',red:'#dc2626',green:'#15803d',yellow:'#a16207',blue:'#1d4ed8',magenta:'#7e22ce',cyan:'#0e7490',white:'#475569',brightBlack:'#64748b',brightRed:'#dc2626',brightGreen:'#15803d',brightYellow:'#a16207',brightBlue:'#1d4ed8',brightMagenta:'#7e22ce',brightCyan:'#0e7490',brightWhite:'#0f172a'};
const systemTheme=window.matchMedia('(prefers-color-scheme: light)');
let themeMode=preferences.theme;
function applyTheme(){
 const light=themeMode==='light'||themeMode==='system'&&systemTheme.matches;
 const changed=document.documentElement.dataset.theme!==(light?'light':'dark');
 document.documentElement.dataset.theme=light?'light':'dark';
 const theme=light?LIGHT_TERMINAL_THEME:DARK_TERMINAL_THEME;
 TERMINAL_APPEARANCE.theme=theme;
 if(changed)for(const h of terminalHighlights){h.term.options.theme=theme;h.invalidate();}
 document.getElementById('theme-mode').value=themeMode;
}
document.getElementById('theme-mode').addEventListener('change',event=>{
 try{savePreferences({theme:event.target.value});}catch(e){document.getElementById('highlight-status').textContent=e.message;}
 themeMode=preferences.theme;applyTheme();
});
systemTheme.addEventListener('change',()=>{if(themeMode==='system')applyTheme();});
applyTheme();
