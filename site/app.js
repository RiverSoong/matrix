(function () {
  const root = document.documentElement;
  const buttons = document.querySelectorAll('[data-lang-set]');
  const titles = {
    zh: 'Matrix · 艾森豪威尔矩阵任务管理',
    en: 'Matrix · Eisenhower Matrix Task Manager',
  };
  const descriptions = {
    zh: '本地优先的艾森豪威尔矩阵桌面任务管理器：四象限看板、按需智能建议、实时负载与 MCP/Agent Skill，开源 MIT。',
    en: 'A local-first Eisenhower Matrix desktop task manager: four-quadrant board, on-demand AI suggestions, live workload and MCP/Agent Skills. MIT licensed.',
  };

  function apply(lang) {
    const next = lang === 'en' ? 'en' : 'zh';
    root.dataset.lang = next;
    document.title = titles[next];
    const desc = document.getElementById('meta-desc');
    if (desc) desc.content = descriptions[next];
    document.querySelectorAll('[data-zh][data-en]').forEach((el) => {
      el.textContent = el.dataset[next];
    });
    buttons.forEach((btn) => {
      btn.classList.toggle('active', btn.dataset.langSet === next);
      btn.setAttribute('aria-pressed', String(btn.dataset.langSet === next));
    });
    try {
      localStorage.setItem('matrix-site-lang', next);
    } catch (_) {
      // Private browsing may block storage; the toggle still works in memory.
    }
  }

  let initial = 'zh';
  try {
    initial = localStorage.getItem('matrix-site-lang') || '';
  } catch (_) {}
  if (!initial && navigator.language.toLowerCase().startsWith('en')) initial = 'en';
  apply(initial);

  buttons.forEach((btn) => {
    btn.addEventListener('click', () => apply(btn.dataset.langSet));
  });
})();
