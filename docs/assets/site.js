(() => {
  const root = document.documentElement;
  document.getElementById('theme')?.addEventListener('click', () => {
    root.dataset.theme = root.dataset.theme === 'dark' ? 'light' : 'dark';
    localStorage.setItem('theme', root.dataset.theme);
  });
  document.getElementById('menu')?.addEventListener('click', () => document.querySelector('.side')?.classList.toggle('open'));

  for (const pre of document.querySelectorAll('pre')) {
    const text = pre.textContent;
    const button = document.createElement('button');
    button.className = 'copy';
    button.textContent = 'Copy';
    button.onclick = async () => { await navigator.clipboard.writeText(text); button.textContent = 'Copied'; setTimeout(() => (button.textContent = 'Copy'), 1500); };
    pre.append(button);
  }

  const toc = document.querySelector('.toc div');
  if (toc) {
    for (const h of document.querySelectorAll('.content h2, .content h3')) {
      h.id ||= h.textContent.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
      const a = document.createElement('a');
      a.href = '#' + h.id;
      a.textContent = h.textContent;
      if (h.tagName === 'H3') a.className = 'sub';
      toc.append(a);
    }
    toc.parentElement.hidden = !toc.children.length;
  }

  // Search reads the other pages the first time it is used.
  const box = document.getElementById('search');
  if (box) {
    const links = [...document.querySelectorAll('.side a')];
    let texts;
    const load = () => (texts ||= Promise.all(links.map(a => fetch(a.href).then(r => r.text())
      .then(t => new DOMParser().parseFromString(t, 'text/html').querySelector('.content')?.textContent.toLowerCase() ?? '')
      .catch(() => ''))));
    box.addEventListener('input', async () => {
      const q = box.value.trim().toLowerCase();
      const pages = await load();
      links.forEach((a, i) => (a.hidden = q && !(a.textContent.toLowerCase().includes(q) || pages[i].includes(q))));
    });
  }
})();
