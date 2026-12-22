const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const js = fs.readFileSync(require('node:path').join(__dirname,'review.js'),'utf8');
const {reviewSplitDiff,reviewLanguage,reviewTokens,reviewVerdict,reviewGates,reviewTruncation} = vm.runInNewContext(js + '\n({reviewSplitDiff,reviewLanguage,reviewTokens,reviewVerdict,reviewGates,reviewTruncation})',{TextEncoder,TextDecoder});
const plain = o => JSON.parse(JSON.stringify(o));

test('split Git diff tracks both line numbers, distinguishes +++ inside a hunk, and keeps paths with spaces',()=>{
 const raw = ['diff --git a/specs/case one.yaml b/specs/case one.yaml','index 123..456 100644','--- a/specs/case one.yaml\t','+++ b/specs/case one.yaml\t','@@ -3,2 +8,3 @@',' root:','--- old content','+++ new content','+  enabled: true','\\ No newline at end of file','diff --git a/B.java b/B.java','--- a/B.java','+++ b/B.java','@@ -12 +12 @@','-void oldName() {}','+void newName() {}'].join('\n');
 const {files}=reviewSplitDiff(raw);
 assert.equal(files.length,2);
 assert.equal(files[0].path,'specs/case one.yaml');
 assert.equal(files[0].plus,2);
 assert.equal(files[0].minus,1);
 assert.deepEqual(plain(files[0].hunks[0].lines),[
  {kind:'ctx',old:3,now:8,code:'root:'},{kind:'del',old:4,now:'',code:'-- old content'},
  {kind:'add',old:'',now:9,code:'++ new content'},{kind:'add',old:'',now:10,code:'  enabled: true'},
  {kind:'note',code:'\\ No newline at end of file'},
 ]);
 assert.equal(files[1].hunks[0].lines[1].now,12);
});

test('preserve rename, deletion, binary metadata and truncation',()=>{
 const raw=String.raw`diff --git "a/E.csv" "b/Est\303\264rno.csv"
 rename from E.csv
 rename to "Est\303\264rno.csv"
 diff --git a/deleted.go b/deleted.go
 --- a/deleted.go
 +++ /dev/null
 @@ -20 +0,0 @@
 -func old() {}
 diff --git a/logo.png b/logo.png
 Binary files a/logo.png and b/logo.png differ`.replaceAll('\n ','\n');
 const result=reviewSplitDiff(raw+'\n'+reviewTruncation+'\n');
 assert.deepEqual(plain(result.files.map(f=>f.path)),['Estôrno.csv','deleted.go','logo.png']);
 assert.equal(result.files[1].hunks[0].lines[0].now,'');
 assert.match(result.files[2].meta[0],/^Binary files/);
 assert.equal(result.limited,true);
 assert.equal(reviewSplitDiff('summary only').prefix,'summary only');
});

test('highlight by language without modifying the reviewed text',()=>{
 assert.equal(reviewLanguage('REFUND.JAVA'),'Java');
 assert.equal(reviewLanguage('p.yml'),'YAML');
 assert.equal(reviewLanguage('x.unknown'),'Texto');
 for (const [source,lang] of [['  max_value_cents: 7500 # limit','YAML'],['  void check() { /* sample // note */ run(7500); }','Java'],['{"name":"<b>text</b>"}','JSON']]) {
  const tokens=plain(reviewTokens(source,lang));
  assert.ok(tokens.some(([style])=>style==='key'));
  assert.equal(tokens.map(t=>t[1]).join(''),source);
 }
 assert.deepEqual(plain(reviewTokens('<aside>','Texto')),[['','<aside>']]);
});

test('render only recognized Goldfish verdicts and count actual gates',()=>{
 assert.deepEqual(plain(reviewVerdict('{"verdict":"approved","findings":null}')),{approved:true,findings:[]});
 assert.deepEqual(plain(reviewVerdict('{"verdict":"changes_requested","findings":["AC2: falta teste",""]}')),{approved:false,findings:['AC2: falta teste']});
 for (const bad of ['','{','{"verdict":"unexpected"}','{"verdict":"approved","findings":[3]}']) assert.equal(reviewVerdict(bad),null);
 const gates=reviewGates('{"all_green":false,"entries":[{"command":"go test ./...","exit_ok":true},{"command":"npm test","exit_ok":false}]}');
 assert.equal(gates.green,false);
 assert.equal(gates.passed,1);
 assert.equal(reviewGates('{"all_green":true,"entries":[{}]}'),null);
});
