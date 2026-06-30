import redis
import threading
import time
import sys

results = []
def check(name, got, want):
    ok = got == want
    print(f"{'PASS' if ok else 'FAIL'}  {name}: got={got!r} want={want!r}")
    results.append(ok)

# --- Explicit RESP3 ---
r3 = redis.Redis(host='127.0.0.1', port=6379, protocol=3, decode_responses=True)
check("resp3 ping", r3.ping(), True)
r3.delete('h3'); r3.hset('h3', mapping={'a':'1','b':'2'})
# RESP3 returns hgetall as a real map
check("resp3 hgetall", r3.hgetall('h3'), {'a':'1','b':'2'})
r3.delete('z3'); r3.zadd('z3', {'x':1.5,'y':2.5})
check("resp3 zscore double", r3.zscore('z3','x'), 1.5)
check("resp3 zrange ws", r3.zrange('z3',0,-1,withscores=True),
      [['x',1.5],['y',2.5]])

# --- SCAN iteration ---
r = redis.Redis(host='127.0.0.1', port=6379, decode_responses=True)
r.flushdb()
for i in range(50):
    r.set(f'k:{i}', i)
seen = set()
cursor = 0
while True:
    cursor, keys = r.scan(cursor, match='k:*', count=10)
    seen.update(keys)
    if cursor == 0:
        break
check("scan found all 50", len(seen), 50)

# --- Pub/Sub ---
sub = redis.Redis(host='127.0.0.1', port=6379, decode_responses=True)
p = sub.pubsub()
p.subscribe('news')
# consume the subscribe confirmation
msg = p.get_message(timeout=2)
check("subscribe confirm", msg['type'], 'subscribe')

got_msgs = []
def listen():
    for m in p.listen():
        if m['type'] == 'message':
            got_msgs.append(m['data'])
            break
t = threading.Thread(target=listen, daemon=True)
t.start()
time.sleep(0.3)
n = r.publish('news', 'hello')
check("publish delivered count", n, 1)
t.join(timeout=2)
check("message received", got_msgs, ['hello'])

# --- Pattern subscribe ---
pp = sub.pubsub()
pp.psubscribe('ev.*')
pp.get_message(timeout=2)  # psubscribe confirm
pgot = []
def plisten():
    for m in pp.listen():
        if m['type'] == 'pmessage':
            pgot.append((m['pattern'], m['channel'], m['data']))
            break
pt = threading.Thread(target=plisten, daemon=True)
pt.start()
time.sleep(0.3)
r.publish('ev.signup', 'user42')
pt.join(timeout=2)
check("pmessage received", pgot, [('ev.*', 'ev.signup', 'user42')])

# --- WATCH / optimistic lock ---
r.set('counter', '1')
with r.pipeline() as pipe:
    pipe.watch('counter')
    val = int(pipe.get('counter'))
    pipe.multi()
    pipe.set('counter', str(val + 1))
    check("watched exec", pipe.execute(), [True])
check("counter incremented", r.get('counter'), '2')

# --- SET with options ---
r.delete('opt')
check("set nx first", r.set('opt', 'a', nx=True), True)
check("set nx again", r.set('opt', 'b', nx=True), None)
check("set xx exists", r.set('opt', 'c', xx=True), True)
check("get after xx", r.get('opt'), 'c')
check("set ex", r.set('opt', 'd', ex=100), True)
check("ttl set by ex", 90 < r.ttl('opt') <= 100, True)
check("set keepttl", r.set('opt', 'e', keepttl=True), True)
check("ttl kept", 90 < r.ttl('opt') <= 100, True)

passed = sum(results)
print(f"\n{passed}/{len(results)} passed")
sys.exit(0 if passed == len(results) else 1)
