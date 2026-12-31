// Prints what should be sent now and isn't yet, from posts.json (Facebook), instagram.json and threads.json. Send it, then
// put its address in "sent". A post more than a day late is left out: better skipped than out of place.
//   node docs/social/due.cjs ["2027-01-05 12:05"]    (Jakarta time; default now)
const jakarta = (ms) => new Date(ms + 7 * 36e5).toISOString().slice(0, 16).replace('T', ' ');
const now = process.argv[2] ?? jakarta(Date.now());
const dayBefore = jakarta(Date.parse(`${now.replace(' ', 'T')}:00+07:00`) - 864e5);
for (const file of ['posts', 'instagram', 'threads']) {
  for (const post of require(`./${file}.json`)) {
    const when = post.when ?? (post.time && `${post.date} ${post.time}`);
    // "waits" says where a post is scheduled already; one without a time is older than this list, or still an "idea".
    if (when && when <= now && when > dayBefore && !post.sent && !post.waits) console.log(file, JSON.stringify(post, null, 1));
  }
}
