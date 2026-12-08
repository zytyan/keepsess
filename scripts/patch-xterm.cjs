// Reapply keepsess's render notification patch to upstream xterm.js 5.5.0.
// No build-time dependency: the patched asset is committed and embedded by Go.
const fs=require('node:fs'),path=require('node:path');
const file=path.join(__dirname,'../internal/web/assets/vendor/xterm.js');
const changes=[
 ['fill(e,t=!1){if(t)for(let t=0;t<this.length;', 'fill(e,t=!1){if(!t)this._keepsessReceiveTime=void 0;if(t)for(let t=0;t<this.length;'],
 ['lineFeed(){return this._dirtyRowTracker.markDirty', 'lineFeed(){this._activeBuffer.lines.get(this._activeBuffer.ybase+this._activeBuffer.y)._keepsessReceiveTime=this._keepsessReceiveTime||"";return this._dirtyRowTracker.markDirty'],
 // Reception metadata follows buffer lines through scrolling and reflow.
 ['if(i&&this._activeBuffer.x){const e=f.getWidth', 'f._keepsessReceiveTime=this._keepsessReceiveTime||"";if(i&&this._activeBuffer.x){const e=f.getWidth'],
 ['copyCellsFrom(e,t,i,s,r){const n=e._data;', 'copyCellsFrom(e,t,i,s,r){if(s)this._keepsessReceiveTime=e._keepsessReceiveTime;const n=e._data;'],
 ['copyFrom(e){this.length!==e.length?', 'copyFrom(e){this._keepsessReceiveTime=e._keepsessReceiveTime;this.length!==e.length?'],
 ['clone(){const e=new h(0);e._data=', 'clone(){const e=new h(0);e._keepsessReceiveTime=this._keepsessReceiveTime;e._data='],
 // DOM glyphs and cell metrics must share browser font substitution/minimum sizing.
 ['try{this._measureStrategy=this.register(new d(this._optionsService))}catch{this._measureStrategy=this.register(new l(e,t,this._optionsService))}','/* keepsess DOM metrics */this._measureStrategy=this.register(new l(e,t,this._optionsService));'],
 ['this.register(this._renderService.onRenderedViewportChange((e=>this._onRender.fire(e))))','this.register(this._renderService.onRender((e=>this._onRender.fire(e))))'],
 ['this._widthCache,-1,-1))}}get _terminalSelector()', 'this._widthCache,-1,-1))}this._terminal._onRender.fire({start:e,end:t})}get _terminalSelector()'],
 ['n?(o===s?t:r)-1:-1))}}};t.DomRenderer=', 'n?(o===s?t:r)-1:-1))}this._terminal._onRender.fire({start:i,end:s})}};t.DomRenderer='],
 ['renderRows(e,t){const i=this._bufferService.buffer,s=i.ybase+i.y', 'renderRows(e,t){if(this._terminal._keepsessDOMRenderFilter&&!this._terminal._keepsessDOMRenderFilter(e,t))return;const i=this._bufferService.buffer,s=i.ybase+i.y'],
 ['r=Math.min(r,this._bufferService.cols);const a=this._bufferService.buffer,h=a.ybase+a.y', 'r=Math.min(r,this._bufferService.cols);if(this._terminal._keepsessDOMRenderFilter&&!this._terminal._keepsessDOMRenderFilter(i,s))return;const a=this._bufferService.buffer,h=a.ybase+a.y'],
 ['get onRender(){return this._core.onRender}', 'get onRender(){return this._core.onRender}registerDOMRenderFilter(e){const t=this._core;if(t._keepsessDOMRenderFilter)throw Error("DOM render filter already registered");t._keepsessDOMRenderFilter=e;return{dispose:()=>{if(t._keepsessDOMRenderFilter===e)t._keepsessDOMRenderFilter=void 0}}}'],
 // Per-chunk reception timestamps travel with WriteBuffer entries so stream
 // writes can batch in one render frame without losing line-level timestamps.
 ['this._writeBuffer=[],this._callbacks=[],', 'this._writeBuffer=[],this._callbacks=[],this._keepsessTimes=[],this._nextKeepsessTime=void 0,'],
 ['this._writeBuffer.push(e),this._callbacks.push(t),void this._innerWrite()', 'this._writeBuffer.push(e),this._callbacks.push(t),this._keepsessTimes.push(this._nextKeepsessTime),this._nextKeepsessTime=void 0,void this._innerWrite()'],
 ['this._writeBuffer.push(e),this._callbacks.push(t)}', 'this._writeBuffer.push(e),this._callbacks.push(t),this._keepsessTimes.push(this._nextKeepsessTime),this._nextKeepsessTime=void 0}'],
 ['const e=this._writeBuffer[this._bufferOffset],s=this._action(e,t);', 'const e=this._writeBuffer[this._bufferOffset];if(this._keepsessTimes[this._bufferOffset]!==void 0&&this._onKeepsessTime)this._onKeepsessTime(this._keepsessTimes[this._bufferOffset]);const s=this._action(e,t);'],
 ['this._callbacks=this._callbacks.slice(this._bufferOffset),this._bufferOffset=0', 'this._callbacks=this._callbacks.slice(this._bufferOffset),this._keepsessTimes=this._keepsessTimes.slice(this._bufferOffset),this._bufferOffset=0'],
 ['this._writeBuffer.length=0,this._callbacks.length=0,', 'this._writeBuffer.length=0,this._callbacks.length=0,this._keepsessTimes.length=0,'],
];
let source=fs.readFileSync(file,'utf8');
for(const [before,after] of changes){
 if(source.split(after).length===2)continue;
 if(source.split(before).length!==2)throw Error('Unexpected xterm build: inspect render notifications before patching');
 source=source.replace(before,after);
}
// Validate substitutions before replacing the embedded browser asset.
new (require('node:vm').Script)(source,{filename:file});
fs.writeFileSync(file,source);console.log('xterm render notification patch applied (idempotent)');
