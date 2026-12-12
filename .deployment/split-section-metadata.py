from pathlib import Path
import re

root=Path(__file__).resolve().parent.parent
changed=[]
backup=root/'.deployment/studio-metadata-before'
for registry in (root/'web/src/features/system-settings').glob('*/section-registry.tsx'):
    source=registry.read_text()
    pairs=re.findall(r"id: '([^']+)',\s*titleKey: '([^']+)'",source)
    if not pairs: raise RuntimeError(f'No definitions in {registry}')
    prefix=re.search(r'export const (\w+)_SECTION_IDS',source)[1]
    type_name=re.search(r'export type (\w+) =',source)[1]
    default=re.search(r"defaultSection: '([^']+)'",source)[1]
    meta=f'{prefix}_SECTION_META'
    ids=f'{prefix}_SECTION_IDS'
    default_name=f'{prefix}_DEFAULT_SECTION'
    def key(section_id):
        parts=section_id.split('-')
        return parts[0]+''.join(p.title() for p in parts[1:])
    license=source[:source.index('*/')+2]
    text=license+'\n\n// Route-safe metadata: no page, component, or runtime dependencies.\n'
    text+=f'export const {meta} = {{\n'
    text+=''.join(f"  {key(i)}: {{ id: '{i}', titleKey: '{title}' }},\n" for i,title in pairs)
    text+='} as const\n\n'
    text+=f'export type {type_name} = (typeof {meta})[keyof typeof {meta}][\'id\']\n'
    text+=f'export const {ids} = Object.values({meta}).map(section => section.id) as [{type_name}, ...{type_name}[]]\n'
    text+=f'export const {default_name} = {meta}.{key(default)}.id\n'
    metadata=registry.with_name('section-metadata.ts')
    if metadata.exists(): raise RuntimeError(f'Already exists: {metadata}')
    old=backup/registry.relative_to(root);old.parent.mkdir(parents=True,exist_ok=True);old.write_text(source)
    source=source.replace(license,license+f"\nimport {{ {meta}, {default_name}, type {type_name} }} from './section-metadata'\nexport {{ {ids}, {default_name}, type {type_name} }} from './section-metadata'",1)
    source=re.sub(r"id: '([^']+)',\s*titleKey: '([^']+)'",lambda m:f'...{meta}.{key(m[1])}',source)
    source=re.sub(r'export type '+type_name+r' = [^\n]+\n','',source)
    source=source.replace(f"defaultSection: '{default}'",f'defaultSection: {default_name}')
    source=re.sub(r'export const '+ids+r' = [^\n]+\n','',source)
    source=re.sub(r'export const '+default_name+r' = [^\n]+\n','',source)
    metadata.write_text(text);registry.write_text(source)
    changed.extend([str(metadata.relative_to(root)),str(registry.relative_to(root))])

for route in (root/'web/src/routes').rglob('*.tsx'):
    source=route.read_text()
    updated=re.sub(r"(@/features/system-settings/[^/'\"]+/)section-registry(?:\.tsx)?(?=['\"])",r'\1section-metadata',source)
    if source==updated: continue
    old=backup/route.relative_to(root);old.parent.mkdir(parents=True,exist_ok=True);old.write_text(source)
    route.write_text(updated);changed.append(str(route.relative_to(root)))
(root/'.deployment/studio-metadata-changes.txt').write_text('\n'.join(changed)+'\n')
print('\n'.join(changed))
