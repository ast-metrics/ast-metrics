// The imports of a TypeScript project as the compiler resolves them: the file
// each specifier names, and the file that declares each imported name.
const ts = require('typescript'), path = require('path');
const [repo, tsconfig, ...roots] = process.argv.slice(2);
const cfgPath = path.resolve(repo, tsconfig);
const raw = ts.readConfigFile(cfgPath, ts.sys.readFile).config || {};
const parsed = ts.parseJsonConfigFileContent(raw, ts.sys, path.dirname(cfgPath));
const inRoots = f => roots.some(r => f.startsWith(path.resolve(repo, r) + path.sep));
const walk = d => ts.sys.readDirectory(d, ['.ts', '.tsx'], ['**/node_modules/**', '**/dist/**'], undefined);
const files = roots.flatMap(r => walk(path.resolve(repo, r))).filter(f => !f.endsWith('.d.ts'));
const options = { ...parsed.options, noEmit: true, skipLibCheck: true, types: [] };
const program = ts.createProgram(files, options), checker = program.getTypeChecker();
const host = ts.createCompilerHost(options);
const own = f => f && !f.includes('node_modules') && !f.endsWith('.d.ts') && inRoots(path.resolve(f));
const rel = f => path.relative(path.resolve(repo), path.resolve(f));
const moduleEdges = new Set(), declaring = new Set();
for (const sf of program.getSourceFiles()) {
  if (!own(sf.fileName)) continue;
  const visit = node => {
    if ((ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) && node.moduleSpecifier && ts.isStringLiteral(node.moduleSpecifier)) {
      const r = ts.resolveModuleName(node.moduleSpecifier.text, sf.fileName, options, host).resolvedModule;
      if (r && own(r.resolvedFileName) && r.resolvedFileName !== sf.fileName) moduleEdges.add(rel(sf.fileName) + '\t' + rel(r.resolvedFileName));
      const names = [];
      if (ts.isImportDeclaration(node) && node.importClause) {
        if (node.importClause.name) names.push(node.importClause.name);
        const b = node.importClause.namedBindings;
        if (b && ts.isNamedImports(b)) b.elements.forEach(e => names.push(e.name));
      }
      if (ts.isExportDeclaration(node) && node.exportClause && ts.isNamedExports(node.exportClause)) node.exportClause.elements.forEach(e => names.push(e.name));
      for (const n of names) {
        let s = checker.getSymbolAtLocation(n);
        try { if (s && s.flags & ts.SymbolFlags.Alias) s = checker.getAliasedSymbol(s); } catch (e) { s = null; }
        for (const d of (s && s.declarations) || []) {
          const f = d.getSourceFile().fileName;
          if (own(f) && f !== sf.fileName) declaring.add(rel(sf.fileName) + '\t' + rel(f));
        }
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
}
console.log(JSON.stringify({ files: program.getSourceFiles().filter(f => own(f.fileName)).map(f => rel(f.fileName)), module: [...moduleEdges].map(e => e.split('\t')), declaring: [...declaring].map(e => e.split('\t')) }));
