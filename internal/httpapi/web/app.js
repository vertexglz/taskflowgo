'use strict';

const paths = {
  grid:'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z',
  zap:'m13 2-9 12h7l-1 8 10-12h-7l1-8Z',
  'check-circle':'M22 11.1V12a10 10 0 1 1-5.9-9.1 M22 4 12 14l-3-3',
  edit:'m16 3 5 5-12 12-6 1 1-6L16 3Z M13 6l5 5',
  archive:'M3 3h18v5H3z M5 8v13h14V8 M10 12h4',
  sparkles:'m12 3 2.5 6.5L21 12l-6.5 2.5L12 21l-2.5-6.5L3 12l6.5-2.5L12 3Z M20 2v4 M18 4h4',
  refresh:'M20 7a9 9 0 1 0 1 9 M20 3v5h-5',
  plus:'M12 5v14 M5 12h14',
  layers:'m12 3 10 5-10 5L2 8l10-5Z M2 12l10 5 10-5 M2 16l10 5 10-5',
  clock:'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0 M12 6v6l4 2',
  trending:'m3 17 6-6 4 4 8-10 M15 5h6v6',
  upload:'M12 16V3 M7 8l5-5 5 5 M4 16v5h16v-5',
  download:'M12 3v13 M7 11l5 5 5-5 M4 16v5h16v-5',
  search:'M21 21l-5-5 M18 10a8 8 0 1 1-16 0 8 8 0 0 1 16 0',
  filter:'M3 5h18 M6 12h12 M10 19h4',
  columns:'M3 4h18v16H3z M9 4v16 M15 4v16',
  list:'M8 6h13 M8 12h13 M8 18h13 M3 6h.01 M3 12h.01 M3 18h.01',
  x:'m6 6 12 12 M6 18 18 6',
  trash:'M3 6h18 M9 6V3h6v3 M5 6l1 15h12l1-15 M10 10v7 M14 10v7',
  more:'M5 12h.01 M12 12h.01 M19 12h.01',
  flag:'M5 21V3 M5 3c5-4 9 4 14 0v10c-5 4-9-4-14 0',
  calendar:'M3 5h18v16H3z M7 3v4 M17 3v4 M3 10h18',
  play:'m8 5 11 7-11 7V5Z',
  check:'m5 12 4 4L19 6',
};
const icon = (name) => `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${paths[name] || paths.grid}"/></svg>`;
document.querySelectorAll('[data-icon]').forEach(el => { el.innerHTML = icon(el.dataset.icon); });
const $ = id => document.getElementById(id);
const esc = value => String(value ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const statuses = {todo:'К выполнению',in_progress:'В работе',done:'Завершено',cancelled:'Отменено'};
const priorities = {high:'Высокий',medium:'Средний',low:'Низкий'};
const allowed = {todo:['todo','in_progress','cancelled'],in_progress:['in_progress','done','cancelled'],done:['done'],cancelled:['cancelled']};
const sectionNames = {all:'Все задачи',focus:'В фокусе',done:'Завершённые',drafts:'Черновики',cancelled:'Отменённые'};
const sectionHeadings = {
  all:['Каждой задаче — своё место','От первой идеи до готового результата. В вашем ритме.'],
  focus:['Главное — перед глазами','Задачи в работе и важные дела, которые ждут вашего внимания.'],
  done:['Посмотрите, сколько уже сделано','Ваши маленькие и большие победы собраны здесь.'],
  drafts:['Идеи заслуживают продолжения','Несохранённые изменения на этом устройстве. Вернитесь к ним в удобный момент.'],
  cancelled:['Оставьте место для важного','Задачи, которые больше не требуют вашего внимания.'],
};
const storageKey = 'taskflow.drafts.v1';
let tasks = [], section = 'all', view = 'board', loaded = false, drafts = {}, storageOK = true;
let editing = null, draftKey = null, baseline = '', busy = false, pendingDelete = null, toastTimer;
try { const value = JSON.parse(localStorage.getItem(storageKey) || '{}'); if (value && !Array.isArray(value) && typeof value === 'object') drafts = value; } catch { storageOK = false; }
// Ignore malformed records rather than preventing the application from loading.
drafts = Object.fromEntries(Object.entries(drafts).filter(([, d]) => d && typeof d.title === 'string' && typeof d.description === 'string' && priorities[d.priority] && statuses[d.status]));

function persistDrafts() {
  try { localStorage.setItem(storageKey, JSON.stringify(drafts)); storageOK = true; }
  catch { storageOK = false; }
}
function toast(message) {
  clearTimeout(toastTimer); $('toast').textContent = message; $('toast').hidden = false;
  toastTimer = setTimeout(() => { $('toast').hidden = true; }, 5000);
}
async function api(path, options = {}) {
  let response;
  try { response = await fetch(path, {...options, headers:{'Content-Type':'application/json',...options.headers}}); }
  catch { throw new Error('Нет связи с сервером. Проверьте, запущен ли TaskFlow.'); }
  if (response.status === 204) return null;
  let result;
  try { result = await response.json(); } catch { throw new Error('Сервер вернул неожиданный ответ. Попробуйте обновить страницу.'); }
  if (!response.ok) { const error = new Error(result.error || 'Не удалось выполнить запрос'); error.status = response.status; throw error; }
  return result;
}

function updateTask(result) {
  const i = tasks.findIndex(t => t.id === result.id);
  if (i === -1) tasks.unshift(result); else tasks[i] = result;
  render();
}
async function load() {
  $('refresh').disabled = true;
  try {
    tasks = await api('/api/tasks'); loaded = true;
    $('load-error').hidden = true;
    $('sync-status').classList.remove('offline');
    $('sync-status').textContent = `Обновлено в ${new Date().toLocaleTimeString('ru-RU',{hour:'2-digit',minute:'2-digit'})}`;
    render();
  } catch (error) {
    $('load-error').textContent = error.message + ' Нажмите кнопку обновления вверху.'; $('load-error').hidden = false;
    $('sync-status').textContent = 'Нет соединения'; $('sync-status').classList.add('offline');
    if (!loaded) $('task-content').innerHTML = empty('Не удалось загрузить задачи','Ваши данные остаются в базе. Восстановите соединение и обновите страницу.','refresh');
  } finally { $('refresh').disabled = false; }
}

function matches(t) {
  const query = $('search').value.trim().toLocaleLowerCase('ru');
  return (!query || (t.title+' '+t.description).toLocaleLowerCase('ru').includes(query)) && (!$('priority-filter').value || t.priority === $('priority-filter').value);
}
function sortItems(items) {
  const rank = {high:0,medium:1,low:2};
  return items.sort((a,b) => {
    switch ($('sort').value) {
      case 'title': return a.title.localeCompare(b.title, 'ru');
      case 'priority': return rank[a.priority]-rank[b.priority] || new Date(b.created_at || b.savedAt)-new Date(a.created_at || a.savedAt);
      case 'old': return new Date(a.created_at || a.savedAt)-new Date(b.created_at || b.savedAt);
      default: return new Date(b.created_at || b.savedAt)-new Date(a.created_at || a.savedAt);
    }
  });
}
function scopedTasks() {
  return tasks.filter(t => {
    if (section === 'focus') return t.status === 'in_progress' || (t.status === 'todo' && t.priority === 'high');
    if (section === 'done' || section === 'cancelled') return t.status === section;
    return t.status !== 'cancelled';
  });
}
function date(value, full = false) {
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return '';
  return d.toLocaleDateString('ru-RU', full ? {day:'numeric',month:'long',year:'numeric'} : {day:'numeric',month:'short'});
}
function badge(priority) { return `<span class="priority-badge priority-${esc(priority)}">${icon('flag')}${esc(priorities[priority])}</span>`; }
function actions(t) {
  const next = t.status === 'todo' ? ['in_progress','play','Начать'] : t.status === 'in_progress' ? ['done','check','Готово'] : null;
  return `<div class="card-actions">${next ? `<button class="card-action" data-action="status" data-id="${esc(t.id)}" data-next="${next[0]}" aria-label="${next[2]}: ${esc(t.title)}">${icon(next[1])}${next[2]}</button>` : ''}<button class="card-action delete-action" data-action="delete" data-id="${esc(t.id)}" aria-label="Удалить: ${esc(t.title)}" title="Удалить задачу">${icon('trash')}</button></div>`;
}
function card(t) {
  return `<article class="task-card" data-status="${esc(t.status)}"><div class="card-top">${badge(t.priority)}<button class="card-edit" data-action="edit" data-id="${esc(t.id)}" aria-label="Редактировать: ${esc(t.title)}">${icon('edit')}</button></div><button class="card-title" data-action="edit" data-id="${esc(t.id)}">${esc(t.title)}</button>${t.description ? `<p class="card-description">${esc(t.description)}</p>` : ''}<div class="card-footer"><span class="card-date" title="Создано ${date(t.created_at,true)}">${icon('calendar')}${date(t.created_at)}</span>${actions(t)}</div></article>`;
}
function empty(title, copy, action = '') {
  return `<div class="empty-state"><div class="empty-symbol">${icon(section === 'done' ? 'check-circle' : section === 'drafts' ? 'edit' : 'layers')}</div><h3>${esc(title)}</h3><p>${esc(copy)}</p>${action ? `<button class="button primary" data-action="${action}">${icon(action === 'refresh' ? 'refresh' : 'plus')}${action === 'refresh' ? 'Обновить' : 'Создать первую задачу'}</button>` : ''}</div>`;
}
function render() {
  const active = tasks.filter(t => t.status !== 'cancelled');
  const done = tasks.filter(t => t.status === 'done').length;
  const progress = tasks.filter(t => t.status === 'in_progress').length;
  const percent = active.length ? Math.round(done/active.length*100) : 0;
  $('all-count').textContent = active.length;
  $('focus-count').textContent = tasks.filter(t => t.status === 'in_progress' || (t.status === 'todo' && t.priority === 'high')).length;
  $('done-count').textContent = done; $('cancelled-count').textContent = tasks.length-active.length;
  $('draft-count').textContent = Object.keys(drafts).length;
  $('stat-all').textContent = tasks.length; $('stat-progress').textContent = progress; $('stat-done').textContent = done;
  $('stat-percent').textContent = percent; $('progress-fill').style.width = percent+'%';
  const reasonWord = done % 10 === 1 && done % 100 !== 11 ? 'повод' : done % 10 >= 2 && done % 10 <= 4 && (done % 100 < 12 || done % 100 > 14) ? 'повода' : 'поводов';
  $('completion-copy').textContent = done ? `${done} ${reasonWord} гордиться собой` : 'Начало больших свершений';
  $('breadcrumb-title').textContent = sectionNames[section];
  $('page-title').innerHTML = esc(sectionHeadings[section][0])+'<span>.</span>';
  $('page-subtitle').textContent = sectionHeadings[section][1];
  $('tasks-title').textContent = section === 'all' ? 'Мои задачи' : sectionNames[section];
  document.querySelectorAll('[data-section]').forEach(b => { b.classList.toggle('active', b.dataset.section === section); b.setAttribute('aria-current', b.dataset.section === section ? 'page' : 'false'); });
  $('board-view').classList.toggle('active', view === 'board'); $('list-view').classList.toggle('active', view === 'list');
  $('board-view').setAttribute('aria-pressed', String(view === 'board')); $('list-view').setAttribute('aria-pressed', String(view === 'list'));
  $('board-view').disabled = section === 'drafts'; $('list-view').disabled = section === 'drafts';
  if (section === 'drafts') { renderDrafts(); return; }
  const filtered = sortItems(scopedTasks().filter(matches));
  $('visible-count').textContent = filtered.length;
  if (!loaded) return;
  if (!filtered.length && (tasks.length || section !== 'all' || $('search').value || $('priority-filter').value)) {
    const narrowed = $('search').value || $('priority-filter').value;
    $('task-content').innerHTML = empty(narrowed ? 'Ничего не нашлось' : section === 'done' ? 'Победы ещё впереди' : section === 'focus' ? 'Можно выдохнуть' : section === 'cancelled' ? 'Здесь пока пусто' : 'Всё под контролем', narrowed ? 'Попробуйте другой запрос или измените приоритет.' : section === 'focus' ? 'Начните задачу или назначьте ей высокий приоритет — она появится здесь.' : section === 'done' ? 'Когда завершите первую задачу, она появится в этом разделе.' : 'Новые задачи ждут вас на основной доске.'); return;
  }
  const welcome = !tasks.length ? empty('Освободите место для главного','Добавьте первую задачу. Разделите большой план на понятные шаги и двигайтесь в своём ритме.','new') : '';
  if (view === 'list') {
    $('task-content').innerHTML = welcome + (filtered.length ? `<div class="list-container"><table class="task-table"><thead><tr><th>ЗАДАЧА</th><th>СТАТУС</th><th>ПРИОРИТЕТ</th><th>СОЗДАНА</th><th><span class="sr-only">Действия</span></th></tr></thead><tbody>${filtered.map(t => `<tr><td><button class="card-title" data-action="edit" data-id="${esc(t.id)}">${esc(t.title)}</button></td><td><span class="status-label"><span class="status-dot"></span>${esc(statuses[t.status])}</span></td><td>${badge(t.priority)}</td><td>${date(t.created_at)}</td><td>${actions(t)}</td></tr>`).join('')}</tbody></table></div>` : '');
  } else if (section === 'done' || section === 'cancelled') {
    $('task-content').innerHTML = `<div class="single-section">${filtered.map(card).join('')}</div>`;
  } else {
    $('task-content').innerHTML = welcome + `<div class="board">${['todo','in_progress','done'].map(status => {
      const items = filtered.filter(t => t.status === status);
      return `<section class="column" data-status="${status}" aria-label="${statuses[status]}"><div class="column-heading"><span class="status-dot"></span><h3>${statuses[status]}</h3><span class="column-count">${items.length}</span>${status === 'todo' ? `<button class="icon-button" data-action="new" aria-label="Добавить задачу">${icon('plus')}</button>` : ''}</div><div class="cards">${items.map(card).join('') || `<div class="empty-column">${status === 'todo' ? 'Новые идеи начинаются здесь' : status === 'in_progress' ? 'Здесь будут задачи в работе' : 'Здесь будут ваши победы'}</div>`}</div>${status === 'todo' ? `<button class="column-add" data-action="new">${icon('plus')}Добавить задачу</button>` : ''}</section>`;
    }).join('')}</div>`;
  }
}

function renderDrafts() {
  const entries = sortItems(Object.entries(drafts).map(([key,d]) => ({...d,key})).filter(matches));
  $('visible-count').textContent = entries.length;
  $('task-content').innerHTML = entries.length ? `<div class="single-section">${entries.map(d => `<article class="task-card draft-card"><p class="draft-caption">${d.id ? 'Изменения задачи' : 'Новая задача'} · ${date(d.savedAt)}</p><button class="card-title" data-action="draft" data-key="${esc(d.key)}">${esc(d.title || 'Без названия')}</button><p class="card-description">${esc(d.description || 'Продолжите с того места, где остановились.')}</p><div class="card-footer">${badge(d.priority)}<div class="card-actions"><button class="text-button" data-action="draft" data-key="${esc(d.key)}">Продолжить</button><button class="card-action delete-action" data-action="discard" data-key="${esc(d.key)}" aria-label="Удалить черновик ${esc(d.title)}">${icon('trash')}</button></div></div></article>`).join('')}</div>` : empty('Все идеи на своих местах','Незаконченные правки автоматически сохраняются здесь. Они останутся на этом устройстве после перезагрузки.');
}
function formValue() {
  return {title:$('task-title').value,description:$('task-description').value,priority:$('task-priority').value,status:$('task-status').value || 'todo'};
}
function saveDraft() {
  if (!draftKey || busy) return;
  const value = formValue();
  const meaningful = editing ? JSON.stringify(value) !== baseline : value.title.trim() || value.description.trim();
  if (meaningful) drafts[draftKey] = {...value,id:editing?.id || null,version:editing?.version || 0,savedAt:new Date().toISOString()};
  else delete drafts[draftKey];
  persistDrafts();
  $('draft-state').textContent = storageOK ? meaningful ? 'Черновик сохранён на этом устройстве' : 'Черновик сохраняется на этом устройстве' : 'Хранилище браузера недоступно. Не закрывайте страницу.';
  $('draft-count').textContent = Object.keys(drafts).length;
}
function updateCounters() {
  const a = [...$('task-title').value].length, b = [...$('task-description').value].length;
  $('title-count').textContent = `${a} / 200`; $('description-count').textContent = `${b} / 500`;
  $('task-title').setCustomValidity(a > 200 ? 'Не больше 200 символов' : !$('task-title').value.trim() ? 'Введите название задачи' : '');
  $('task-description').setCustomValidity(b > 500 ? 'Не больше 500 символов' : '');
}
function statusOptions(current, selected) {
  const values = allowed[current] || ['todo'];
  $('task-status').innerHTML = values.map(s => `<option value="${s}">${statuses[s]}</option>`).join('');
  $('task-status').value = values.includes(selected) ? selected : current;
}
function openEditor(t = null, key = null) {
  editing = t ? {...t} : null;
  draftKey = key || (t ? 'task:'+t.id : 'new:'+crypto.randomUUID());
  const existing = drafts[draftKey];
  const base = t || {title:'',description:'',priority:'medium',status:'todo'};
  baseline = JSON.stringify({title:base.title,description:base.description,priority:base.priority,status:base.status});
  const value = existing || base;
  if (existing?.id && editing) editing.version = existing.version;
  $('task-form').reset();
  $('task-title').value = value.title; $('task-description').value = value.description; $('task-priority').value = value.priority;
  statusOptions(base.status, value.status);
  $('status-field').hidden = !editing;
  $('editor-heading').textContent = editing ? 'Детали задачи' : 'Новая задача';
  $('editor-intro').textContent = editing ? 'Изменения попадут на доску только после сохранения.' : 'Запишите главное. К деталям можно вернуться позже.';
  $('save-task').textContent = editing ? 'Сохранить изменения' : 'Создать задачу';
  $('task-meta').textContent = editing ? `Создана ${date(editing.created_at,true)} · Версия ${editing.version}` : '';
  $('form-error').hidden = true; $('draft-notice').hidden = !existing;
  $('draft-notice').textContent = existing ? 'Восстановлен ваш черновик. Проверьте изменения перед сохранением.' : '';
  if (existing && t && t.version !== existing.version) showConflict(t);
  $('draft-state').textContent = storageOK ? 'Черновик сохраняется на этом устройстве' : 'Хранилище браузера недоступно. Не закрывайте страницу.';
  updateCounters(); $('editor').showModal(); $('task-title').focus();
}
function showConflict(current) {
  $('draft-notice').hidden = false;
  $('draft-notice').innerHTML = `<strong>В базе уже версия ${current.version}.</strong><br>Название: ${esc(current.title)}<br>Описание: ${esc(current.description || 'Без описания')}<br>Приоритет: ${priorities[current.priority]}. Статус: ${statuses[current.status]}.<br><button type="button" class="text-button" id="rebase-draft">Я сравнил изменения. Применить мой черновик к этой версии</button>`;
  $('rebase-draft').addEventListener('click', () => {
    const selected = $('task-status').value;
    editing = {...current};
    baseline = JSON.stringify({title:current.title,description:current.description,priority:current.priority,status:current.status});
    statusOptions(current.status, selected);
    $('task-meta').textContent = `Создана ${date(current.created_at,true)} · Версия ${current.version}`;
    $('draft-notice').textContent = 'Актуальная версия загружена. Проверьте поля и сохраните изменения.';
    $('form-error').hidden = true; saveDraft();
  });
}
function closeEditor() {
  if (busy) return; saveDraft(); $('editor').close(); draftKey = null; editing = null; render();
}
function discardDraft(key) {
  delete drafts[key]; persistDrafts(); render();
}

$('task-form').addEventListener('input', () => { updateCounters(); saveDraft(); });
$('task-form').addEventListener('change', () => { updateCounters(); saveDraft(); });
$('task-form').addEventListener('submit', async event => {
  event.preventDefault(); if (busy) return;
  updateCounters(); if (!$('task-form').reportValidity()) return;
  saveDraft(); busy = true; $('save-task').disabled = true; $('discard-draft').disabled = true; $('form-error').hidden = true;
  const value = formValue();
  try {
    const result = editing ? await api('/api/tasks/'+encodeURIComponent(editing.id),{method:'PUT',body:JSON.stringify({...value,version:editing.version})}) : await api('/api/tasks',{method:'POST',body:JSON.stringify({title:value.title,description:value.description,priority:value.priority})});
    delete drafts[draftKey]; persistDrafts();
    const wasEditing = !!editing;
    if (!wasEditing) { section = 'all'; $('search').value = ''; $('priority-filter').value = ''; }
    $('editor').close(); draftKey = null; editing = null; updateTask(result);
    toast(wasEditing ? 'Изменения сохранены' : 'Задача добавлена. Первый шаг сделан!');
  } catch (error) {
    $('form-error').textContent = error.message; $('form-error').hidden = false;
    if (error.status === 409 && editing) {
      try { const current = await api('/api/tasks/'+encodeURIComponent(editing.id)); updateTask(current); showConflict(current); } catch { /* Keep the draft if the task was deleted or connection failed. */ }
    }
  } finally { busy = false; $('save-task').disabled = false; $('discard-draft').disabled = false; }
});
$('editor').addEventListener('cancel', event => { event.preventDefault(); closeEditor(); });
$('close-editor').addEventListener('click', closeEditor);
$('discard-draft').addEventListener('click', () => { if (busy) return; discardDraft(draftKey); $('editor').close(); draftKey = null; editing = null; toast('Черновик удалён'); });
$('new-task').addEventListener('click', () => openEditor());
$('refresh').addEventListener('click', load);
document.querySelectorAll('[data-section]').forEach(b => b.addEventListener('click', () => { section = b.dataset.section; render(); }));
['search','priority-filter','sort'].forEach(id => $(id).addEventListener(id === 'search' ? 'input' : 'change', render));
$('board-view').addEventListener('click', () => { view = 'board'; render(); });
$('list-view').addEventListener('click', () => { view = 'list'; render(); });

$('task-content').addEventListener('click', async event => {
  const button = event.target.closest('[data-action]'); if (!button) return;
  const {action,id,key,next} = button.dataset;
  if (action === 'new') { openEditor(); return; }
  if (action === 'refresh') { load(); return; }
  if (action === 'discard') { discardDraft(key); toast('Черновик удалён'); return; }
  if (action === 'draft') {
    const d = drafts[key]; if (!d) return;
    if (d.id) {
      const t = tasks.find(t => t.id === d.id);
      if (!t) { toast('Исходная задача удалена. Черновик открыт как новая задача.'); d.id = null; d.version = 0; }
      openEditor(t || null, key);
    } else openEditor(null, key);
    return;
  }
  const t = tasks.find(t => t.id === id); if (!t) return;
  if (action === 'edit') { openEditor(t); return; }
  if (action === 'delete') {
    pendingDelete = {...t}; $('confirmation-copy').textContent = `«${t.title}» будет удалена вместе с её черновиком.`;
    $('confirmation').showModal(); $('cancel-delete').focus(); return;
  }
  if (action === 'status') {
    if (drafts['task:'+id]) { openEditor(t); toast('Сначала сохраните или удалите черновик этой задачи'); return; }
    button.disabled = true;
    try { updateTask(await api('/api/tasks/'+encodeURIComponent(id),{method:'PUT',body:JSON.stringify({title:t.title,description:t.description,priority:t.priority,status:next,version:t.version})})); toast(next === 'done' ? 'Ещё одна победа! Задача завершена.' : 'Задача в работе'); }
    catch (error) { toast(error.message); if (error.status === 409 || error.status === 404) await load(); }
    finally { button.disabled = false; }
  }
});
$('cancel-delete').addEventListener('click', () => { $('confirmation').close(); pendingDelete = null; });
$('confirmation').addEventListener('cancel', () => { pendingDelete = null; });
$('confirm-delete').addEventListener('click', async () => {
  if (!pendingDelete) return;
  const t = pendingDelete; $('confirm-delete').disabled = true; $('cancel-delete').disabled = true;
  try {
    await api('/api/tasks/'+encodeURIComponent(t.id)+'?version='+t.version,{method:'DELETE'});
    tasks = tasks.filter(item => item.id !== t.id);
    Object.keys(drafts).forEach(key => { if (drafts[key].id === t.id) delete drafts[key]; }); persistDrafts(); render(); toast('Задача удалена');
  } catch (error) { toast(error.message); if (error.status === 409 || error.status === 404) await load(); }
  finally { $('confirmation').close(); pendingDelete = null; $('confirm-delete').disabled = false; $('cancel-delete').disabled = false; }
});

$('import').addEventListener('click', () => $('import-file').click());
$('import-file').addEventListener('change', async event => {
  const file = event.target.files[0]; if (!file) return;
  $('import').disabled = true;
  try {
    if (file.size > 4*1024*1024) throw new Error('Файл должен быть не больше 4 МБ');
    let body; try { body = JSON.parse(await file.text()); } catch { throw new Error('В файле некорректный JSON'); }
    const result = await api('/api/import',{method:'POST',body:JSON.stringify(body)});
    await load(); toast(`Импортировано задач: ${result.imported}`);
  } catch (error) { toast(error.status === 409 ? 'Импорт отменён: в файле есть ID существующих задач. Данные не изменены.' : error.message); }
  finally { $('import').disabled = false; event.target.value = ''; }
});
document.addEventListener('keydown', event => {
  const typing = ['INPUT','TEXTAREA','SELECT'].includes(document.activeElement?.tagName);
  if (!$('editor').open && !$('confirmation').open && !typing && !event.ctrlKey && !event.metaKey && !event.altKey) {
    if (event.key === '/') { event.preventDefault(); $('search').focus(); }
    if (event.key.toLowerCase() === 'n') { event.preventDefault(); openEditor(); }
  }
});
window.addEventListener('storage', event => {
  if (event.key !== storageKey) return;
  // Do not replace this tab's active draft while the user is editing it.
  try {
    const other = JSON.parse(event.newValue || '{}');
    if (!other || typeof other !== 'object' || Array.isArray(other)) return;
    if (draftKey && drafts[draftKey]) other[draftKey] = drafts[draftKey];
    drafts = Object.fromEntries(Object.entries(other).filter(([,d]) => d && typeof d.title === 'string' && typeof d.description === 'string' && priorities[d.priority] && statuses[d.status]));
    render();
  } catch { /* Ignore unrelated invalid local data. */ }
});
$('today').textContent = new Date().toLocaleDateString('ru-RU',{day:'numeric',month:'long',weekday:'short'});
load();
