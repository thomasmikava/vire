import { createServer } from 'node:http';
const workshops = { meadow: { room: 'meadow', booked: 10, capacity: 14 } };
createServer((req, res) => {
  res.setHeader('content-type', 'application/json');
  if (req.url === '/health') return res.end('{"ready":true}');
  if (req.url !== '/capacity/meadow') {
    res.statusCode = 404;
    return res.end('{"error":"unknown workshop"}');
  }
  const workshop = workshops.meadow;
  return res.end(JSON.stringify({ room: workshop.room, booked: workshop.booked, seatsAvailable: workshop.capacity - workshop.booked }));
}).listen(Number(process.env.VIRE_PORT),'127.0.0.1');
