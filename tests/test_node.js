const redis = require('redis');

let pass = 0, fail = 0;
function check(name, got, want) {
  const g = JSON.stringify(got), w = JSON.stringify(want);
  const ok = g === w;
  console.log(`${ok ? 'PASS' : 'FAIL'}  ${name}: got=${g} want=${w}`);
  ok ? pass++ : fail++;
}

(async () => {
  const c = redis.createClient({ url: 'redis://127.0.0.1:6379' });
  c.on('error', e => console.error('client error', e.message));
  await c.connect();

  check('ping', await c.ping(), 'PONG');
  await c.set('nk', 'nodeval');
  check('get', await c.get('nk'), 'nodeval');
  check('incr', (await c.set('cnt', '5'), await c.incr('cnt')), 6);
  check('append', await c.append('nk', 'X'), 8);

  await c.del('NL');
  check('rpush', await c.rPush('NL', ['a', 'b', 'c']), 3);
  check('lrange', await c.lRange('NL', 0, -1), ['a', 'b', 'c']);
  check('lpop', await c.lPop('NL'), 'a');

  await c.del('NH');
  check('hset', await c.hSet('NH', { x: '1', y: '2' }), 2);
  check('hgetall', await c.hGetAll('NH'), { x: '1', y: '2' });

  await c.del('NS');
  check('sadd', await c.sAdd('NS', ['p', 'q', 'r']), 3);
  const mem = (await c.sMembers('NS')).sort();
  check('smembers', mem, ['p', 'q', 'r']);

  await c.del('NZ');
  check('zadd', await c.zAdd('NZ', [{ score: 1, value: 'a' }, { score: 2, value: 'b' }]), 2);
  check('zscore', await c.zScore('NZ', 'b'), 2);
  check('zrange', await c.zRange('NZ', 0, -1), ['a', 'b']);

  // transaction via multi
  await c.del('tx');
  const res = await c.multi().set('tx', '10').incr('tx').incr('tx').exec();
  check('multi/exec', res, ['OK', 11, 12]);

  // pub/sub with a second connection
  const sub = c.duplicate();
  await sub.connect();
  const received = [];
  await sub.subscribe('nch', (msg) => received.push(msg));
  await new Promise(r => setTimeout(r, 200));
  check('publish count', await c.publish('nch', 'hi-from-node'), 1);
  await new Promise(r => setTimeout(r, 300));
  check('message received', received, ['hi-from-node']);

  await sub.quit();
  await c.quit();
  console.log(`\n${pass}/${pass + fail} passed`);
  process.exit(fail === 0 ? 0 : 1);
})();
