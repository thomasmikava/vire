// Entry point for ui/syntax.js. Bundle with Shiki 4.6.0 and esbuild 0.28.1
// using --bundle --platform=browser --format=esm --target=es2022 --minify.
import { createHighlighterCore } from 'shiki/core';
import { createJavaScriptRegexEngine } from 'shiki/engine/javascript';
import light from '@shikijs/themes/github-light-default';
import dark from '@shikijs/themes/github-dark-default';
import c from '@shikijs/langs/c';
import cpp from '@shikijs/langs/cpp';
import csharp from '@shikijs/langs/csharp';
import css from '@shikijs/langs/css';
import docker from '@shikijs/langs/docker';
import dotenv from '@shikijs/langs/dotenv';
import go from '@shikijs/langs/go';
import html from '@shikijs/langs/html';
import ini from '@shikijs/langs/ini';
import java from '@shikijs/langs/java';
import javascript from '@shikijs/langs/javascript';
import json from '@shikijs/langs/json';
import jsonc from '@shikijs/langs/jsonc';
import json5 from '@shikijs/langs/json5';
import jsx from '@shikijs/langs/jsx';
import kotlin from '@shikijs/langs/kotlin';
import make from '@shikijs/langs/make';
import markdown from '@shikijs/langs/markdown';
import php from '@shikijs/langs/php';
import prisma from '@shikijs/langs/prisma';
import python from '@shikijs/langs/python';
import ruby from '@shikijs/langs/ruby';
import rust from '@shikijs/langs/rust';
import shellscript from '@shikijs/langs/shellscript';
import sql from '@shikijs/langs/sql';
import swift from '@shikijs/langs/swift';
import toml from '@shikijs/langs/toml';
import tsx from '@shikijs/langs/tsx';
import typescript from '@shikijs/langs/typescript';
import vue from '@shikijs/langs/vue';
import xml from '@shikijs/langs/xml';
import yaml from '@shikijs/langs/yaml';

const highlighter = await createHighlighterCore({
  engine: createJavaScriptRegexEngine({ forgiving: true }),
  themes: [light, dark],
  langs: [
    c, cpp, csharp, css, docker, dotenv, go, html, ini, java, javascript, json, jsonc, json5,
    jsx, kotlin, make, markdown, php, prisma, python, ruby, rust, shellscript, sql, swift,
    toml, tsx, typescript, vue, xml, yaml
  ]
});

export function tokenize(code, lang) {
  return highlighter.codeToTokens(code, {
    lang, themes: { light: light.name, dark: dark.name }, defaultColor: false
  }).tokens;
}
