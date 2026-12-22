// Render only the evidence included in the approval request. The decision code
// still posts the original request ID, not anything derived from the diff.
const reviewTruncation = '[Prévia limitada. Abra o diff completo localmente para revisar esta árvore.]';

function reviewGitPath(field) {
 if (field === '/dev/null') return '';
 // Git quotes paths containing control characters or non-ASCII bytes, and
 // writes non-ASCII bytes as octal escapes. Decode those bytes together.
 if (field.startsWith('"')) {
  const quoted = /^"((?:\\.|[^"\\])*)"/.exec(field);
  if (!quoted) return field;
  const utf8 = new TextEncoder(), data = [];
  for (const piece of quoted[1].match(/\\[0-7]{3}|\\.|[^\\]+/g) || []) {
   if (/^\\[0-7]{3}$/.test(piece)) data.push(parseInt(piece.slice(1), 8));
   else if (piece[0] === '\\') data.push(...utf8.encode(({a:'\x07', b:'\b', f:'\f', n:'\n', r:'\r', t:'\t', v:'\x0b'})[piece[1]] ?? piece[1]));
   else for (const byte of utf8.encode(piece)) data.push(byte);
  }
  return new TextDecoder().decode(Uint8Array.from(data));
 }
 // Git adds a tab separator after an unquoted name containing spaces.
 return field.split('\t', 1)[0];
}

function reviewSplitDiff(raw) {
 const files = [], prefix = [];
 let file, hunk, limited = false;
 const prefixedPath = value => reviewGitPath(value).replace(/^[ab]\//, '');
 for (const line of raw.replaceAll('\r\n', '\n').replace(/\n$/, '').split('\n')) {
  if (line === reviewTruncation) { limited = true; continue; }
  if (line.startsWith('diff --git ')) {
   // Fall back to the header for metadata-only and binary files, which may
   // not have ---/+++ records. Those records take priority when present.
   const namePart = line.slice(11);
   const quoted = /("(?:\\.|[^"\\])*"|b\/.*)$/.exec(namePart);
   const bare = namePart.lastIndexOf(' b/');
   const name = namePart.endsWith('"') && quoted?.[1]?.startsWith('"') ? quoted[1] : bare >= 0 ? namePart.slice(bare + 1) : namePart;
   file = {path:prefixedPath(name), oldPath:'', newPath:'', renamed:'', header:line, meta:[], hunks:[], plus:0, minus:0};
   files.push(file); hunk = null; continue;
  }
  if (!file) { prefix.push(line); continue; }
  const range = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@/.exec(line);
  if (range) {
   hunk = {label:line, old:Number(range[1]), now:Number(range[3]), oldLeft:Number(range[2] ?? 1), newLeft:Number(range[4] ?? 1), lines:[]};
   file.hunks.push(hunk); continue;
  }
  if (hunk && line.startsWith('\\ ')) { hunk.lines.push({kind:'note', code:line}); continue; }
  if (hunk && (hunk.oldLeft || hunk.newLeft) && /^[ +\-]/.test(line)) {
   const sign = line.charAt(0), old = sign !== '+', now = sign !== '-';
   hunk.lines.push({kind:sign === '+' ? 'add' : sign === '-' ? 'del' : 'ctx', old:old ? hunk.old++ : '', now:now ? hunk.now++ : '', code:line.slice(1)});
   if (old) hunk.oldLeft--;
   if (now) hunk.newLeft--;
   if (sign === '+') file.plus++;
   if (sign === '-') file.minus++;
   continue;
  }
  if (!hunk && line.startsWith('--- ')) file.oldPath = prefixedPath(line.slice(4));
  else if (!hunk && line.startsWith('+++ ')) file.newPath = prefixedPath(line.slice(4));
  else if (!hunk && /^(rename|copy) to /.test(line)) file.renamed = reviewGitPath(line.replace(/^(rename|copy) to /, ''));
  file.meta.push(line);
 }
 for (const f of files) f.path = f.renamed || f.newPath || f.oldPath || f.path;
 return {files, prefix:prefix.join('\n'), limited};
}

function reviewVerdict(raw) {
 if (typeof raw !== 'string' || !raw.trim()) return null;
 try {
  const v = JSON.parse(raw);
  if (!['approved','changes_requested'].includes(v?.verdict) || (v.findings != null && (!Array.isArray(v.findings) || v.findings.some(f => typeof f !== 'string')))) return null;
  return {approved:v.verdict === 'approved', findings:(v.findings || []).filter(f => f.trim())};
 } catch { return null; }
}

function reviewGates(raw) {
 if (typeof raw !== 'string' || !raw.trim()) return null;
 try {
  const r = JSON.parse(raw);
  if (typeof r?.all_green !== 'boolean' || !Array.isArray(r.entries) || r.entries.some(e => typeof e?.command !== 'string' || typeof e.exit_ok !== 'boolean')) return null;
  const passed = r.entries.filter(e => e.exit_ok).length;
  return {entries:r.entries, passed, green:r.all_green && passed > 0 && passed === r.entries.length, error:r.error};
 } catch { return null; }
}

const reviewLanguages = {
 yaml:'YAML', yml:'YAML', java:'Java', js:'JavaScript', mjs:'JavaScript', cjs:'JavaScript', jsx:'JavaScript',
 ts:'TypeScript', tsx:'TypeScript', json:'JSON', go:'Go', py:'Python', sh:'Shell', bash:'Shell',
};
const reviewKeywords = {
 Java:'abstract assert boolean break byte case catch char class const continue default double else enum extends final finally float for if implements import instanceof int interface long native new package private protected public record return short static super switch synchronized this throw throws try var void volatile while true false null',
 JavaScript:'async await break case catch class const continue default delete do else export extends finally for function if import in instanceof let new return static super switch this throw try typeof var void while yield true false null undefined',
 TypeScript:'abstract as async await break case catch class const continue declare default else enum export extends finally for function if implements import in interface let new private protected public readonly return static super switch this throw try type typeof var void while yield true false null undefined never unknown string number boolean',
 Go:'break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var true false nil',
 Python:'and as assert async await break class continue def del elif else except False finally for from global if import in is lambda None nonlocal not or pass raise return True try while with yield',
 Shell:'if then else elif fi for in do done case esac function export local return exit',
};
const reviewKeywordSets = new Map(Object.entries(reviewKeywords).map(([language, words]) => [language,new Set(words.split(' '))]));

function reviewLanguage(path) {
 const suffix = /\.([a-z0-9]+)$/i.exec(path)?.[1].toLowerCase();
 return Object.hasOwn(reviewLanguages, suffix) ? reviewLanguages[suffix] : 'Texto';
}

function reviewTokens(code, language) {
 if (language === 'Texto') return [['',code]];
 const config = language === 'YAML' || language === 'JSON';
 const hashComment = language === 'YAML' || language === 'Python' || language === 'Shell';
 const slashComment = !config && !hashComment;
 const lex = /"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|`(?:\\.|[^`\\])*`|\/\/|\/\*|#|@[A-Za-z_$][\w$]*|\b(?:0x[\da-fA-F]+|\d+(?:\.\d+)?)\b|[A-Za-z_$][\w$-]*/g;
 const tokens = [];
 let end = 0;
 for (const m of code.matchAll(lex)) {
  const value=m[0], start=m.index, next=start+value.length;
  if (start<end) continue;
  if (start>end) tokens.push(['',code.slice(end,start)]);
  if ((value === '#' && hashComment && (start === 0 || /\s/.test(code[start-1]))) || (slashComment && (value === '//' || value === '/*'))) {
   if (value === '/*' && code.indexOf('*/',next)>=0) {
    end = code.indexOf('*/',next)+2; tokens.push(['comment',code.slice(start,end)]); continue;
   }
   tokens.push(['comment',code.slice(start)]); end=code.length; break;
  }
  const quoted=/^["'`]/.test(value), isKey=config && /^\s*:/.test(code.slice(next)) && !/^[#\/]/.test(value);
  const kind=isKey || reviewKeywordSets.get(language)?.has(value) || (config && /^(true|false|null)$/.test(value)) ? 'key' :
   quoted ? 'str' : /^\d/.test(value) ? 'num' : (value.startsWith('@') && language==='Java') || (!config && /^\s*\(/.test(code.slice(next))) ? 'name' : '';
  tokens.push([kind,value]); end=next;
 }
 if (end<code.length) tokens.push(['',code.slice(end)]);
 return tokens;
}

function reviewSection(title, icon, subtitle, extra='') {
 const section=el('section',null,'approval-section '+extra), top=el('div',null,'approval-section-top');
 const label=el('div',null,'approval-section-label'), copy=el('div'), mark=el('span',null,'approval-icon');
 mark.append(mapIcon(icon)); copy.append(el('h3',title),el('p',subtitle,'meta'));
 label.append(mark,copy);top.append(label);section.append(top);return {section,top};
}

function reviewRaw(text, label) {
 const details=el('details',null,'approval-raw'), pre=el('pre',text);
 pre.tabIndex=0;pre.setAttribute('aria-label',label);details.append(el('summary',label),pre);return details;
}

function reviewBadge(text, tone) {
 return el('span',text,'approval-chip '+tone);
}

function reviewRenderVerdict(raw) {
 const result=reviewVerdict(raw);
 const {section,top}=reviewSection('Review goldfish','goldfish',result ? 'Veredito automatizado desta revisão' : raw ? 'Formato do veredito não reconhecido.' : 'Nenhum veredito vinculado a este pedido.');
 if (!result) {
  if (raw) section.append(reviewRaw(raw,'Ver conteúdo original'));
  return section;
 }
 top.append(reviewBadge(result.approved ? '✓ Aprovado' : '× Reprovado',result.approved ? 'ok' : 'bad'));
 const findings=el('ul',null,'approval-findings');
 for (const finding of result.findings) {
  const row=el('li'), item=el('span'), prefix=/^(AC[\w.-]+:)(\s.*)$/s.exec(finding);
  if (prefix) item.append(el('strong',prefix[1]),document.createTextNode(prefix[2]));
  else item.textContent=finding;
  row.append(item);findings.append(row);
 }
 if (findings.children.length) section.append(el('p','Achados do review','approval-findings-label'),findings);
 else section.append(el('p','Nenhum achado informado.','meta approval-section-note'));
 return section;
}

function reviewRenderGates(raw) {
 const result=reviewGates(raw);
 const {section,top}=reviewSection('Gates','Gates',result ? 'Vinculados a esta revisão' : raw ? 'Relatório apresentado para esta revisão.' : 'Nenhum relatório vinculado a este pedido.','approval-gates');
 if (result) {
  const count=result.entries.length;
  top.append(reviewBadge(count ? `${result.green?'✓ ':''}${result.passed} de ${count} passaram` : 'Sem resultados',result.green?'ok':count?'bad':'neutral'));
  const gates=el('ul',null,'approval-gates-list');
  for (const item of result.entries) {
   const gate=el('li',null,item.exit_ok?'ok':'bad');
   gate.append(el('b',item.exit_ok?'✓':'×'),el('code',item.command));gates.append(gate);
  }
  if (count) section.append(gates);
  if (typeof result.error==='string' && result.error) section.append(el('p',result.error,'meta approval-section-note'));
 }
 if (raw) section.append(reviewRaw(raw,'Ver relatório dos gates'));
 return section;
}

function reviewRenderDiff(raw) {
 const model=reviewSplitDiff(raw || ''), files=model.files;
 const note=files.length ? `${files.length} ${model.limited?(files.length===1?'arquivo exibido':'arquivos exibidos'):(files.length===1?'arquivo alterado':'arquivos alterados')}` : raw ? 'Mudanças desta revisão.' : 'O pedido não traz alterações em diff.';
 const {section,top}=reviewSection('Diff do candidato','Dev',note,'approval-diff');
 if (!files.length) {
  if (raw) { const pre=el('pre',raw,'approval-fallback');pre.tabIndex=0;pre.setAttribute('aria-label','Diff do candidato');section.append(pre); }
  return section;
 }
 if (model.limited) section.append(el('p',reviewTruncation.slice(1,-1),'approval-diff-limit'));
 if (model.prefix.trim()) section.append(reviewRaw(model.prefix,'Ver início do diff'));
 const controls=el('div',null,'approval-diff-nav'), position=el('span');
 position.setAttribute('aria-live','polite');
 const prev=button('‹',()=>selectFile(active-1)), next=button('›',()=>selectFile(active+1));
 prev.setAttribute('aria-label','Arquivo anterior');next.setAttribute('aria-label','Próximo arquivo');
 if (files.length>1) {controls.append(prev,position,next);top.append(controls);}
 const shell=el('div',null,'approval-diff-shell'+(files.length===1?' one-file':'')), list=el('nav',null,'approval-file-nav');
 list.setAttribute('aria-label','Arquivos alterados');
 const pane=el('div',null,'approval-file-pane'), chooser=el('div',null,'approval-mobile-chooser'), picker=el('select');
 picker.setAttribute('aria-label','Arquivo alterado');picker.onchange=()=>selectFile(Number(picker.value));chooser.append(picker);
 const view=el('div',null,'approval-file-view');
 const tabButtons=[];
 for (let i=0;i<files.length;i++) {
  const path=files[i].path, slash=path.lastIndexOf('/'), name=path.slice(slash+1), folder=path.slice(0,slash+1);
  const tab=button(name||path,()=>selectFile(i),'approval-file-tab');
  tab.title=path;
  if (folder) tab.append(el('small',folder));
  list.append(tab);tabButtons.push(tab);
  const option=el('option',path);option.value=String(i);picker.append(option);
 }
 if (files.length>1) {shell.append(list);pane.append(chooser);}
 pane.append(view);shell.append(pane);section.append(shell);
 let active=0;
 function selectFile(index) {
  if (index<0 || index>=files.length) return;
  active=index;picker.value=String(index);
  position.textContent=`${index+1} de ${files.length}`;
  prev.setAttribute('aria-disabled',String(index===0));next.setAttribute('aria-disabled',String(index===files.length-1));
  for (let i=0;i<files.length;i++) tabButtons[i].setAttribute('aria-pressed',String(i===index));
  const file=files[index], slash=file.path.lastIndexOf('/'), language=reviewLanguage(file.path);
  const head=el('div',null,'approval-file-head'), label=el('div');
  label.append(el('b',file.path.slice(slash+1)||file.path));
  if (slash>=0) label.append(el('small',file.path.slice(0,slash+1)));
  const count=el('span',null,'approval-counts');
  count.append(el('b',`+${file.plus}`),document.createTextNode(' '),el('b',`−${file.minus}`));
  head.append(label,el('span',language,'approval-lang'),count);
  view.replaceChildren(head);
  if (file.hunks.length) {
   const code=el('div',null,'approval-code-scroll');
   code.tabIndex=0;code.setAttribute('role','region');code.setAttribute('aria-label',`Diff de ${file.path}`);
   for (const hunk of file.hunks) {
    if (file.hunks.length>1) code.append(el('div',hunk.label,'approval-hunk'));
    for (const line of hunk.lines) {
     if (line.kind==='note') {code.append(el('div',line.code,'approval-hunk'));continue;}
     const row=el('div',null,'approval-diffline '+line.kind), body=el('code');
     for (const [kind,text] of reviewTokens(line.code,language)) {
      body.append(kind?el('span',text,'approval-syn-'+kind):document.createTextNode(text));
     }
     row.append(el('span',line.old,'ln'),el('span',line.now,'ln'),el('span',line.kind==='add'?'+':line.kind==='del'?'−':'','sign'),body);
     code.append(row);
    }
   }
   view.append(code);
  }
  const meta=file.meta.filter(s=>!(/^(index |--- |\+\+\+ )/.test(s))).filter(Boolean);
  if (meta.length || !file.hunks.length) view.append(reviewRaw([file.header,...file.meta].join('\n'),'Ver detalhes do arquivo'));
  if (!file.hunks.length) view.append(el('p','Nenhuma alteração de texto exibida para este arquivo.','meta approval-section-note'));
 }
 selectFile(0);return section;
}
