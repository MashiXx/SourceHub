// File type groups of the project explorer: extension → group → lucide icon + group colour.
// One small table instead of an icon theme keeps the app light (spec §5.2).
import type { Component } from 'svelte'
import { File, FileArchive, FileBraces, FileCode, FileCodeCorner, FileImage, FileText, Folder } from '@lucide/svelte'

export type FileGroup = 'code' | 'web' | 'data' | 'doc' | 'image' | 'binary' | 'other'

export const FILE_GROUPS: readonly FileGroup[] = ['code', 'web', 'data', 'doc', 'image', 'binary', 'other']

const table: Record<Exclude<FileGroup, 'other'>, string> = {
  code:
    'java kt kts scala groovy gradle c h cc cpp cxx hpp hh hxx inl m mm cs vb fs fsx go rs py pyw pyi rb php pl pm lua swift dart ' +
    'js mjs cjs jsx ts mts cts tsx sh bash zsh fish ps1 psm1 bat cmd sql r jl ex exs erl hrl clj cljs hs elm ml mli nim zig v asm s ' +
    'cmake mk mak make proto thrift graphql gql',
  web: 'html htm xhtml css scss sass less styl svelte vue astro jsp asp aspx cshtml razor ejs hbs handlebars mustache twig php3 phtml',
  data:
    'json jsonc json5 xml xsd xsl xslt yml yaml toml ini cfg conf config properties env csv tsv lock plist sln csproj vcxproj ' +
    'vbproj fsproj props targets resx editorconfig gitignore gitattributes gitmodules npmrc nvmrc babelrc eslintrc prettierrc ' +
    'dockerignore sqlite db mdb',
  doc: 'md markdown mdx txt text rst adoc asciidoc org tex rtf pdf doc docx odt xls xlsx ods ppt pptx odp pages numbers key epub log chm',
  image: 'png jpg jpeg gif bmp ico icns svg webp tif tiff psd ai eps raw heic avif xcf sketch fig',
  binary:
    'zip 7z rar tar gz tgz bz2 xz zst lz lzma cab iso dmg img exe dll so dylib a lib o obj pdb class jar war ear aar apk ipa ' +
    'msi msix deb rpm bin dat pak wasm pyc pyd node woff woff2 ttf otf eot mp3 mp4 wav ogg flac avi mov mkv webm',
}

const byExt = new Map<string, FileGroup>()
for (const [g, list] of Object.entries(table) as [FileGroup, string][]) {
  for (const x of list.split(/\s+/)) if (x && !byExt.has(x)) byExt.set(x, g)
}

/** Names without (or with a misleading) extension that still have an obvious type. */
const byName = new Map<string, FileGroup>([
  ['makefile', 'code'], ['gnumakefile', 'code'], ['dockerfile', 'code'], ['containerfile', 'code'], ['jenkinsfile', 'code'],
  ['rakefile', 'code'], ['gemfile', 'code'], ['podfile', 'code'], ['vagrantfile', 'code'], ['cmakelists.txt', 'code'],
  ['procfile', 'data'], ['license', 'doc'], ['licence', 'doc'], ['readme', 'doc'],
  ['changelog', 'doc'], ['authors', 'doc'], ['copying', 'doc'], ['notice', 'doc'],
])

const baseOf = (path: string) => path.slice(path.lastIndexOf('/') + 1)

/** Lower-case extension of the last path segment ("" for none; a leading dot alone is not one). */
export function fileExt(path: string): string {
  const name = baseOf(path)
  const i = name.lastIndexOf('.')
  return i <= 0 ? '' : name.slice(i + 1).toLowerCase()
}

export function fileGroup(path: string): FileGroup {
  const name = baseOf(path).toLowerCase()
  const named = byName.get(name)
  if (named) return named
  const ext = fileExt(name)
  if (ext) return byExt.get(ext) ?? 'other'
  // Dotfiles: ".gitignore" → its name is its type.
  if (name.startsWith('.')) return byExt.get(name.slice(1)) ?? 'other'
  return 'other'
}

const icons: Record<FileGroup, { icon: Component; colorVar: string }> = {
  code: { icon: FileCode, colorVar: 'var(--graph-0)' },
  web: { icon: FileCodeCorner, colorVar: 'var(--graph-7)' },
  data: { icon: FileBraces, colorVar: 'var(--graph-5)' },
  doc: { icon: FileText, colorVar: 'var(--graph-1)' },
  image: { icon: FileImage, colorVar: 'var(--graph-6)' },
  binary: { icon: FileArchive, colorVar: 'var(--graph-3)' },
  other: { icon: File, colorVar: 'var(--text-muted)' },
}
const folder = { icon: Folder as Component, colorVar: 'var(--graph-2)' }

/** Icon and colour of a row: by file type group, or the folder icon. */
export function fileIcon(path: string, dir: boolean): { icon: Component; colorVar: string } {
  return dir ? folder : icons[fileGroup(path)]
}
