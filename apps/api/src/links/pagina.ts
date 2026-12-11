import { esc } from '../webdav/xml.js';

/** Página do link. Sem JavaScript: a interface da nuvem nunca é servida para fora. */
export function pagina(titulo: string, corpo: string): string {
  return `<!doctype html>
<html lang="pt-BR"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex"><title>${esc(titulo)}</title>
<style>
:root{color-scheme:light dark;--f:#f6f8f8;--t:#14262a;--s:#546a6f;--m:#0d5560;--c:#fff;--l:#d5dfe0}
@media(prefers-color-scheme:dark){:root{--f:#0e1719;--t:#e6eeef;--s:#9db1b5;--m:#6fc3cf;--c:#08282d;--l:#2b3e43}}
body{margin:0;min-height:100dvh;display:grid;place-items:center;background:var(--f);color:var(--t);font:16px/1.5 system-ui,sans-serif}
main{width:min(26rem,calc(100% - 3rem));padding:2rem 0}h1{font-size:1.4rem;line-height:1.3;overflow-wrap:anywhere;margin:0 0 .5rem}
p{color:var(--s);margin:0 0 1.5rem}label{display:block;margin-bottom:1rem}
input{box-sizing:border-box;display:block;width:100%;min-height:2.75rem;margin-top:.25rem;padding:0 .75rem;font:inherit;border:1px solid var(--l);border-radius:6px;background:transparent;color:inherit}
.b{display:block;box-sizing:border-box;width:100%;min-height:3rem;line-height:3rem;border:0;border-radius:6px;background:var(--m);color:var(--c);font:inherit;line-height:3rem;font-weight:600;text-align:center;text-decoration:none;cursor:pointer}
</style></head><body><main>${corpo}</main></body></html>`;
}
