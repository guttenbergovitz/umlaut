// The vendored navigation is a <details> written open. Start it closed where it would cover the page.
const menu = document.querySelector('.admin-navigation');
if (menu && matchMedia('(max-width: 800px)').matches) menu.open = false;
