// The vendored navigation is a <details> written open. Start it closed where it would cover the page.
const menu = document.querySelector('.admin-navigation');
if (menu && matchMedia('(max-width: 800px)').matches) menu.open = false;

// An error link may point at a field on a tab that is not in front.
document.addEventListener('click', event => {
  const link = event.target.closest('a[href^="#field-"]');
  const panel = link && document.getElementById(link.hash.slice(1))?.closest('[role=tabpanel][hidden]');
  if (panel) document.getElementById(panel.getAttribute('aria-labelledby')).click();
});
