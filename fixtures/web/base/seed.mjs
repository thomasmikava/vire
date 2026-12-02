import { writeFileSync } from 'node:fs';
import { join } from 'node:path';

const path = join(process.env.VIRE_DATA_DIR, 'requests.json');
const rows = [
  { id: 'W-104', workshop: 'Seed starting', room: 'Meadow Room', day: 'Thursday, 23 January', status: 'pending', note: 'Learn when to start seeds and how to keep young plants healthy.' },
  { id: 'W-120', workshop: 'Soil and compost', room: 'Maple Studio', day: 'Saturday, 25 January', status: 'approved', note: 'Build a simple compost mix with materials you already have.' }
];
try {
  writeFileSync(path, JSON.stringify(rows), { flag: 'wx' });
} catch (error) {
  if (error.code !== 'EEXIST') throw error;
}
