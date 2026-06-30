import redis
import sys

def check(name, got, want):
    ok = got == want
    print(f"{'PASS' if ok else 'FAIL'}  {name}: got={got!r} want={want!r}")
    return ok

results = []

# RESP2 connection
r = redis.Redis(host='127.0.0.1', port=6379, db=0, decode_responses=True)

results.append(check("ping", r.ping(), True))
results.append(check("set", r.set('foo', 'bar'), True))
results.append(check("get", r.get('foo'), 'bar'))
results.append(check("append", r.append('foo', 'baz'), 6))
results.append(check("get after append", r.get('foo'), 'barbaz'))
results.append(check("strlen", r.strlen('foo'), 6))
results.append(check("getrange", r.getrange('foo', 0, 2), 'bar'))
results.append(check("exists", r.exists('foo'), 1))
results.append(check("del", r.delete('foo'), 1))
results.append(check("get missing", r.get('foo'), None))

# numbers
r.set('n', '10')
results.append(check("incr", r.incr('n'), 11))
results.append(check("incrby", r.incrby('n', 5), 16))
results.append(check("decr", r.decr('n'), 15))
results.append(check("incrbyfloat", float(r.incrbyfloat('n', 1.5)), 16.5))

# expiry
r.set('e', 'v')
results.append(check("expire", r.expire('e', 100), True))
ttl = r.ttl('e')
results.append(check("ttl in range", 90 < ttl <= 100, True))
results.append(check("persist", r.persist('e'), True))
results.append(check("ttl after persist", r.ttl('e'), -1))

# lists
r.delete('L')
results.append(check("rpush", r.rpush('L', 'a', 'b', 'c'), 3))
results.append(check("lpush", r.lpush('L', 'z'), 4))
results.append(check("lrange", r.lrange('L', 0, -1), ['z', 'a', 'b', 'c']))
results.append(check("lindex", r.lindex('L', 1), 'a'))
results.append(check("llen", r.llen('L'), 4))
results.append(check("lpop", r.lpop('L'), 'z'))
results.append(check("rpop", r.rpop('L'), 'c'))
results.append(check("lrem", r.lrem('L', 0, 'a'), 1))

# hashes
r.delete('H')
results.append(check("hset", r.hset('H', mapping={'f1': 'v1', 'f2': 'v2'}), 2))
results.append(check("hget", r.hget('H', 'f1'), 'v1'))
results.append(check("hgetall", r.hgetall('H'), {'f1': 'v1', 'f2': 'v2'}))
results.append(check("hexists", r.hexists('H', 'f1'), True))
results.append(check("hdel", r.hdel('H', 'f1'), 1))
results.append(check("hlen", r.hlen('H'), 1))

# sets
r.delete('S')
results.append(check("sadd", r.sadd('S', 'x', 'y', 'z'), 3))
results.append(check("scard", r.scard('S'), 3))
results.append(check("sismember", r.sismember('S', 'x'), True))
results.append(check("smembers", r.smembers('S'), {'x', 'y', 'z'}))
results.append(check("srem", r.srem('S', 'x'), 1))

# sorted sets
r.delete('Z')
results.append(check("zadd", r.zadd('Z', {'a': 1, 'b': 2, 'c': 3}), 3))
results.append(check("zcard", r.zcard('Z'), 3))
results.append(check("zscore", r.zscore('Z', 'b'), 2.0))
results.append(check("zrange", r.zrange('Z', 0, -1), ['a', 'b', 'c']))
results.append(check("zrange ws", r.zrange('Z', 0, -1, withscores=True),
                     [('a', 1.0), ('b', 2.0), ('c', 3.0)]))
results.append(check("zrank", r.zrank('Z', 'b'), 1))
results.append(check("zincrby", r.zincrby('Z', 5, 'a'), 6.0))
results.append(check("zrangebyscore", r.zrangebyscore('Z', 2, 3), ['b', 'c']))

# transactions
r.delete('tx')
pipe = r.pipeline(transaction=True)
pipe.set('tx', '1')
pipe.incr('tx')
pipe.incr('tx')
results.append(check("multi/exec", pipe.execute(), [True, 2, 3]))

# type
results.append(check("type string", r.type('n'), 'string'))
results.append(check("type list", r.type('L'), 'list'))
results.append(check("type hash", r.type('H'), 'hash'))
results.append(check("type zset", r.type('Z'), 'zset'))

# wrongtype error
try:
    r.lpush('n', 'x')  # n is a string
    results.append(check("wrongtype raises", False, True))
except redis.ResponseError as e:
    results.append(check("wrongtype raises", 'WRONGTYPE' in str(e), True))

passed = sum(results)
total = len(results)
print(f"\n{passed}/{total} passed")
sys.exit(0 if passed == total else 1)
