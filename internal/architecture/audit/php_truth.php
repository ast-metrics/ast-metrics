<?php
// The class dependencies of a PHP project as nikic/php-parser resolves them:
// for every file, the files that declare the classes it names.
require $argv[1] . '/vendor/autoload.php';
use PhpParser\{ParserFactory, NodeTraverser, NodeVisitorAbstract, Node};
use PhpParser\NodeVisitor\NameResolver;
$repo = rtrim($argv[2], '/'); $files = array_filter(explode("\n", stream_get_contents(STDIN)));
$parser = (new ParserFactory)->createForNewestSupportedVersion();
class Collect extends NodeVisitorAbstract {
    public array $declared = [], $used = [], $imported = [];
    public function enterNode(Node $n) {
        if ($n instanceof Node\Stmt\ClassLike && $n->namespacedName) $this->declared[] = $n->namespacedName->toString();
        elseif ($n instanceof Node\Stmt\UseUse || $n instanceof Node\UseItem) { if (($n->type ?? 1) <= 1) $this->imported[] = $n->name->toString(); }
        elseif ($n instanceof Node\Name\FullyQualified) $this->used[] = $n->toString();
    }
}
$declared = []; $uses = []; $imports = [];
foreach ($files as $f) {
    try { $ast = $parser->parse(file_get_contents("$repo/$f")); } catch (Throwable $e) { continue; }
    $t = new NodeTraverser; $t->addVisitor(new NameResolver); $c = new Collect; $t->addVisitor($c); $t->traverse($ast);
    foreach ($c->declared as $d) $declared[strtolower($d)][] = $f;
    $uses[$f] = $c->used; $imports[$f] = $c->imported;
}
$edges = fn($names) => (function () use ($names, $declared) { $out = []; foreach ($names as $f => $list) foreach (array_unique($list) as $n) { $t = $declared[strtolower(ltrim($n, '\\'))] ?? []; if (count($t) === 1 && $t[0] !== $f) $out["$f\t{$t[0]}"] = [$f, $t[0]]; } return array_values($out); })();
$ambiguous = count(array_filter($declared, fn($t) => count($t) > 1));
echo json_encode(['declares' => array_map(fn($t) => $t[0], $declared), 'files' => array_values($files), 'used' => $edges($uses), 'imported' => $edges($imports), 'ambiguous' => $ambiguous]);
