#!/usr/bin/env python3
"""Prepare (never install/reload) nginx config for the completed design build.

Run from any directory after compression and before packaging/deployment.
Uses the HTML entry assets and the actual root route import dependency list;
does not speculate about conditional themed-page chunks or other routes.
--check-firstload validates discovery against the previous proven build only.
"""

import argparse
import json
import re
from pathlib import Path


ROOT = Path(__file__).resolve().parent.parent
DEPLOY = ROOT / '.deployment'
SAFE_URL = re.compile(r'/static/[A-Za-z0-9/_.-]+\.(?:js|css)')


def discover(dist):
    html = (dist / 'index.html').read_text()
    initial = list(dict.fromkeys(re.findall(
        r'(?:src|href)=["\'](/static/[^"\']+\.(?:js|css))["\']', html)))
    if not initial:
        raise RuntimeError('No entry assets found in index.html')
    entry_js = '\n'.join((dist / url.lstrip('/')).read_text()
                         for url in initial if url.endswith('.js'))
    # TanStack generated root route lazy import. Fail closed if its shape changes.
    route = re.findall(
        r'\("/"\)\(\{component:[^;]{0,180}?Promise\.all\(\[([^\]]+)\]\)',
        entry_js,
    )
    if len(route) != 1:
        raise RuntimeError(f'Expected one root route dependency list, found {len(route)}')
    ids = list(dict.fromkeys(re.findall(r'\.e\((\d+)\)', route[0])))
    if not ids:
        raise RuntimeError('Root route has no discoverable async dependencies')
    already_loaded = set()
    for chunks in re.findall(r'\.push\(\[\[([\d,]+)\]', entry_js):
        already_loaded.update(chunks.split(','))
    home = []
    for chunk_id in ids:
        if chunk_id in already_loaded:
            continue
        found_js = False
        for extension, folder in [('js', 'js'), ('css', 'css')]:
            candidates = []
            for path in (dist / 'static' / folder / 'async').glob(f'{chunk_id}.*.{extension}'):
                digest = path.name.split('.')[1]
                mapped = re.search(r'(?:[,{])' + chunk_id + r':"' + re.escape(digest) + r'"', entry_js)
                # Rspack emits a shared constant hash when only one async CSS exists.
                constant_css = extension == 'css' and re.search(
                    r'\.miniCssF=[^;]{0,180}?\+"\.' + re.escape(digest) + r'\.css"', entry_js)
                if mapped or constant_css:
                    candidates.append(path)
            if len(candidates) > 1:
                raise RuntimeError(f'Ambiguous runtime hashes for chunk {chunk_id}/{extension}')
            if candidates:
                home.append('/' + candidates[0].relative_to(dist).as_posix())
                found_js |= extension == 'js'
        if not found_js:
            raise RuntimeError(f'Could not resolve root route JS chunk {chunk_id}')
    assets = list(dict.fromkeys(initial + home))
    for url in assets:
        if not SAFE_URL.fullmatch(url) or '..' in url:
            raise RuntimeError(f'Unsafe asset URL: {url}')
        if not (dist / (url.lstrip('/') + '.br')).is_file():
            raise RuntimeError(f'Missing compressed asset: {url}.br; compress build first')
    return initial, home, assets


def prepare(dist, initial, home, assets):
    proven = (DEPLOY / 'firstload-proxy.conf').read_text()
    # Retain all existing base proxy behavior, remove old build's exact locations.
    base = proven.split('location = / {', 1)[0].rstrip()
    if '#PROXY-END/' not in base or 'proxy_buffering off;' not in base:
        raise RuntimeError('Unexpected proven proxy template')
    root_match = re.search(r'location = / \{(.*?)\n\}', proven, re.S)
    if not root_match:
        raise RuntimeError('Missing proven root route proxy block')
    root_body = re.sub(r'^[ \t]*add_header Link [^\n]*;[ \t]*(?:\n|$)', '', root_match[1], flags=re.M)
    links = ''.join(f'\n    add_header Link "<{url}>; rel=preload; as={"script" if url.endswith(".js") else "style"}";'
                    for url in home)
    blocks = [base, '\n# Root route preloads derived from this build only.\nlocation = / {' + root_body.rstrip() + links + '\n}']
    for index, url in enumerate(assets):
        mime = 'application/javascript' if url.endswith('.js') else 'text/css'
        blocks.append('''
location = URL {
    error_page 418 = @miaoyou_design_br_NUM;
    if ($http_accept_encoding ~* "(?:^|,)\\s*br\\s*(?:,|$)") { return 418; }
    proxy_pass http://127.0.0.1:3000;
    proxy_set_header Host $host;
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_cache off;
    proxy_hide_header Cache-Control;
    proxy_hide_header Expires;
    add_header Vary Accept-Encoding;
    add_header Cache-Control "public, max-age=31536000, immutable";
    add_header Strict-Transport-Security "max-age=31536000" always;
}
location @miaoyou_design_br_NUM {
    root DIST;
    types { }
    default_type MIME;
    gzip off;
    try_files URL.br =404;
    add_header Content-Encoding br;
    add_header Vary Accept-Encoding;
    add_header Cache-Control "public, max-age=31536000, immutable";
    add_header Strict-Transport-Security "max-age=31536000" always;
}
'''.replace('NUM', str(index)).replace('URL', url).replace('DIST', str(dist)).replace('MIME', mime))
    config = '\n'.join(blocks)
    if 'dist-firstload' in config:
        raise RuntimeError('Stale previous-build path in generated config')
    if re.findall(r'add_header Link "<([^>]+)>', config) != home:
        raise RuntimeError('Generated preload headers do not exactly match current home dependencies')
    (DEPLOY / 'design-proxy.conf').write_text(config)
    (DEPLOY / 'design-live-assets.json').write_text(json.dumps(assets, indent=2) + '\n')
    (DEPLOY / 'design-preload-report.json').write_text(json.dumps({
        'initial': initial, 'home': home,
        'initial_brotli_bytes': sum((dist / (p.lstrip('/') + '.br')).stat().st_size for p in initial),
        'home_brotli_bytes': sum((dist / (p.lstrip('/') + '.br')).stat().st_size for p in home),
    }, indent=2) + '\n')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check-firstload', action='store_true')
    args = parser.parse_args()
    dist = ROOT / 'web' / ('dist-firstload' if args.check_firstload else 'dist-design')
    initial, home, assets = discover(dist)
    if args.check_firstload:
        previous = json.loads((DEPLOY / 'firstload-live-assets.json').read_text())
        if assets != previous:
            raise RuntimeError('Discovery differs from proven firstload asset list')
        print(f'Discovery verified: {len(initial)} initial + {len(home)} root-route assets')
    else:
        prepare(dist, initial, home, assets)
        print(f'Prepared design-proxy.conf: {len(initial)} initial + {len(home)} root-route assets; live nginx untouched')


if __name__ == '__main__':
    main()
