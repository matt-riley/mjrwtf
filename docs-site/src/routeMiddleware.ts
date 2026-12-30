import { defineRouteMiddleware } from '@astrojs/starlight/route-data';

export const onRequest = defineRouteMiddleware(({ locals }) => {
	const page = locals.starlightRoute;
	if (page.id !== '404') return;

	// GitHub Pages serves 404.html at arbitrary missing URLs. There is no /404/ page.
	page.head = page.head.filter(({ attrs }) =>
		attrs?.rel !== 'canonical' && attrs?.property !== 'og:url'
	);
});
