// Fixture data belongs to the throwaway server used by the screenshot runner.
export async function shootJournal(page, origin, shoot) {
  const entry = (date, text) => put(`/api/journal/days/${date}/entry`, { text });
  const mood = (date, value, word = '') => put(`/api/journal/days/${date}/mood`, { value, word });
  async function put(path, data) {
    const response = await page.request.put(origin + path, { headers: { Origin: origin }, data });
    if (!response.ok()) throw new Error(`Fixture ${path}: ${response.status()} ${await response.text()}`);
  }
  async function moment(date, text, localTime, photoId) {
    const at = Date.parse(`${date}T${localTime}:00+05:30`) / 1000;
    const response = await page.request.post(`${origin}/api/journal/days/${date}/moments`, {
      headers: { Origin: origin }, data: { text, at, photo_id: photoId },
    });
    if (!response.ok()) throw new Error(`Moment fixture: ${await response.text()}`);
  }
  async function photo() {
    // Use the same sky art that's already served by the test app.
    const asset = await page.request.get(origin + '/img/journal-sky.webp');
    const upload = await page.request.post(origin + '/api/journal/photos', {
      headers: { Origin: origin },
      multipart: { photo: { name: 'sky.webp', mimeType: 'image/webp', buffer: await asset.body() } },
    });
    if (!upload.ok()) throw new Error(`Photo fixture: ${await upload.text()}`);
    return (await upload.json()).id;
  }
  const eight = '2026-12-08';
  const five = '2026-12-05';
  const todayEntry = 'Graphs finally clicked today. BFS on the grid felt slow at first, then **the queue idea** made sense and the rest wrote itself.';
  await entry(eight, `${todayEntry} Chai on the balcony after, the air smelling of rain.`);
  await mood(eight, 3);
  await moment(eight, 'Walked to the lake before the traffic', '07:12');
  await moment(eight, 'Grid BFS, solved on the first run', '13:05');
  await moment(eight, 'Chai on the balcony after the graphs session', '18:42', await photo());
  await entry(five, 'We reached Coorg a little after noon. The road up from Mysuru was green on both sides and the clouds sat low on the hills.\n\n**What I want to remember**\n\n- the smell of wet coffee leaves\n- Amma laughing at the leech story\n- no signal, and not minding\n\n*A slow day. Nothing planned, and it was exactly right.*');
  await mood(five, 4, 'Grateful');
  await moment(five, 'First look at the estate from the road', '12:40');
  await moment(five, 'Mist over the coffee rows, from the homestay porch', '16:15', await photo());
  await moment(five, 'Pepper rasam and nothing else needed', '20:05');
  for (const [date, text, value] of [
    ['2026-12-11', 'Quiet morning with graphs again. Chai on the balcony before work, and the first walk without my phone.', 3],
    ['2026-12-10', 'Skipped the gym and read thirty pages instead. A slow day, and that was fine.', 2],
    ['2026-12-09', 'Binary search finally clicked. Told Amma about it over chai in the evening.', 3],
    ['2026-12-06', 'Lazy Sunday. Laundry, a long call with Appa, and nothing else on the list.', 2],
    ['2026-12-03', 'Gym, legs. Heavy start, better by the third set.', 2],
    ['2026-12-02', 'Finally understood union-find. Wrote it out twice to be sure.', 3],
    ['2026-12-01', 'New month. Planned December on the back of a receipt.', 2],
    ['2026-11-29', 'Cooked dal for the week. Chai and a book on the sofa, no screens after nine.', 3],
    ['2026-11-27', 'A rough day at work. Long walk, early night, nothing more to say.', 0],
    ['2026-11-24', 'Gym, then reading by the window. My chai went cold again.', 2],
    ['2026-11-15', 'Rain all day at the homestay. Chai under a tarp in Coorg, cards after dinner.', 4],
    ['2026-10-04', 'Sunrise from the hill at Hampi. Climbed before chai and regretted nothing.', 4],
  ]) {
    await entry(date, text);
    await mood(date, value);
  }

  await page.clock.setFixedTime(new Date(`${eight}T16:11:00Z`));
  await page.goto(origin + '/journal');
  await page.getByRole('link', { name: 'Keep writing' }).waitFor();
  await shoot(page, 'JournalToday');
  await page.getByRole('button', { name: 'Start' }).click();
  await shoot(page, 'EveningReview');
  await page.getByRole('button', { name: 'Continue to mood' }).click();
  await shoot(page, 'EveningReview__mood');
  await page.getByRole('button', { name: 'Continue', exact: true }).click();
  await shoot(page, 'EveningReview__note');
  await page.getByRole('button', { name: 'Back', exact: true }).click();
  await page.getByRole('button', { name: 'Back', exact: true }).click();
  await page.getByRole('button', { name: 'Close', exact: true }).click();
  await page.getByRole('button', { name: /Mood: Good/ }).click();
  await page.getByRole('button', { name: 'Proud', exact: true }).click();
  await shoot(page, 'MoodB');
  await page.getByRole('button', { name: 'Close', exact: true }).click();
  await page.getByRole('button', { name: 'Add a moment' }).click();
  await page.getByRole('dialog', { name: 'New moment' }).waitFor();
  await page.locator('.j-today').evaluate((element) => element.scrollTo(0, 0));
  await page.getByLabel('One line about this moment').fill('chai on the balcony after the graphs session');
  const asset = await page.request.get(origin + '/img/journal-sky.webp');
  await page.getByLabel('Photo from library').setInputFiles({ name: 'chai.webp', mimeType: 'image/webp', buffer: await asset.body() });
  await page.getByRole('img', { name: 'Selected photo' }).waitFor();
  await page.getByRole('button', { name: 'Good', exact: true }).click();
  await shoot(page, 'MomentSheet');
  await page.getByRole('button', { name: 'Close', exact: true }).click();
  await page.goto(`${origin}/day/${five}`);
  await page.getByRole('article', { name: 'Entry' }).waitFor();
  await shoot(page, 'JournalDay');
  await entry(eight, `${todayEntry}\n\nPush day is still ahead of me. I would like to read twenty pages before bed, even if it is only ten.\n\nChai on the balcony after, the air smelling of rain. *Bengaluru does this every December and I never get used to it.*`);
  await page.goto(`${origin}/day/${eight}?write`);
  await page.getByRole('textbox', { name: 'Entry for this day' }).waitFor();
  await shoot(page, 'JournalDay__write');

  await page.clock.setFixedTime(new Date('2026-12-11T01:35:00Z'));
  await page.goto(origin + '/days');
  await page.getByRole('link', { name: /Quiet morning/ }).waitFor();
  await shoot(page, 'JournalDays');
  await page.getByRole('button', { name: 'Calendar', exact: true }).click();
  await page.getByRole('link', { name: 'Open day' }).waitFor();
  await shoot(page, 'JournalDays__calendar');
  await page.getByRole('link', { name: 'Search entries and moments' }).click();
  await page.getByRole('textbox', { name: 'Search entries and moments' }).fill('chai');
  await page.locator('.j-hit mark').first().waitFor();
  await shoot(page, 'JournalSearch');
  await page.getByRole('textbox', { name: 'Search entries and moments' }).fill('coorg trek');
  await page.getByText('about that yet', { exact: false }).waitFor();
  await shoot(page, 'JournalSearch__no-results');
  await page.clock.setFixedTime(new Date('2026-12-12T01:35:00Z'));
  await page.goto(origin + '/journal');
  await page.getByRole('link', { name: 'Write', exact: true }).waitFor();
  await shoot(page, 'JournalToday__morning');
}
