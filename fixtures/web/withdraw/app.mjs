import { createServer } from 'node:http';
import { readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

const data = join(process.env.VIRE_DATA_DIR, 'requests.json');
const views = new URL('./views/', import.meta.url);
const show = (name, replacements = {}) => {
  let html = readFileSync(new URL(name + '.html', views), 'utf8');
  for (const [key, value] of Object.entries(replacements)) html = html.replaceAll('{{' + key + '}}', value);
  return layout(html);
};
const css = readFileSync(new URL('style.css', views), 'utf8');
function layout(body) {
  return `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Fieldwork Workshops</title><style>${css}</style><header><nav><strong>✳ Fieldwork</strong><a href="/requests">My requests</a><a href="/help">Help</a></nav></header><main>${body}</main></html>`;
}
const rows = () => JSON.parse(readFileSync(data, 'utf8'));
const send = (res, content, status = 200, type = 'text/html') => {
  res.writeHead(status, {'Content-Type': type + '; charset=utf-8'});
  res.end(content);
};
const json = (res, content, status = 200) => send(res, JSON.stringify(content), status, 'application/json');
const redirect = (res, route, headers = {}) => res.writeHead(303, { Location: route, ...headers }).end();

createServer((req, res) => {
  const route = new URL(req.url, 'http://localhost').pathname;
  const member = (req.headers.cookie || '').split('; ').includes('fieldwork=member');
  if (route === '/health') return send(res, 'ok', 200, 'text/plain');
  if (route === '/help') return send(res, show('help'));
  if (route === '/rooms') return send(res, show('rooms'));
  if (route === '/sign-in' && req.method === 'POST') {
    return redirect(res, '/requests', {'Set-Cookie':'fieldwork=member; Path=/; HttpOnly; SameSite=Lax'});
  }
  if (route === '/sign-in') return send(res, show('sign-in'));
  if (route === '/requests' && !member) return send(res, show('restricted'), 403);
  if (route === '/requests') {
    const listing = rows().map(row => `<li><a href="/requests/${row.id}">${row.workshop}</a><span>${row.status}</span></li>`).join('');
    return send(res, show('list', { listing }));
  }
  const withdraw = /^\/(api\/)?requests\/([\w-]+)\/withdraw$/.exec(route);
  if (withdraw && req.method === 'POST') {
    if (!member) return json(res, {error:'Sign in to change requests'}, 403);
    const all = rows();
    const row = all.find(x => x.id === withdraw[2]);
    if (!row) return json(res, {error:'Request missing'}, 404);
    if (row.status !== 'pending') return json(res, {error:'Only pending requests can be withdrawn'}, 409);
    row.status = 'withdrawn';
    row.withdrawnAt = process.env.VIRE_CLOCK;
    writeFileSync(data, JSON.stringify(all));
    return withdraw[1] ? json(res, row) : redirect(res, '/requests/' + row.id);
  }
  const api = /^\/api\/requests\/([\w-]+)$/.exec(route);
  const detail = /^\/requests\/([\w-]+)$/.exec(route);
  if (api || detail) {
    if (!member) return api ? json(res, {error:'Sign in to see requests'}, 403) : send(res, show('restricted'), 403);
    const row = rows().find(x => x.id === (api || detail)[1]);
    if (!row) return json(res, { error: 'Request missing' }, 404);
    return api ? json(res, row) : send(res, show('details', { ...row,
      pending: row.status === 'pending' ? '' : 'hidden',
      withdrawn: row.status === 'withdrawn' ? '' : 'hidden'
    }));
  }
  return json(res, {error:'No such page'}, 404);
}).listen(Number(process.env.VIRE_PORT), '127.0.0.1');
