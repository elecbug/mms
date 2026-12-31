// tests/protocol.py prepends createRoomView and readEvents from the guides.
// The only inputs are synthetic frames and events on stdin.
const assert = require("node:assert/strict");
const {readFileSync} = require("node:fs");
const {frames, events} = JSON.parse(readFileSync(0,"utf8"));

function checkCompactCells() {
  const apply = createRoomView();
  const start = {seq:1, phase:"playing", width:8, height:8, round:1,
    players:[], events:[], marks:[], revealed:[], revealedData:"AAARAQAy"};
  const {opened, state} = apply(start);
  assert.equal(state, start);
  assert.deepEqual(start.revealed, []);
  assert.deepEqual([...opened.values()], [{x:0,y:0,value:0,openedBy:"start"}, {x:1,y:0,value:1,openedBy:"p1"}]);
  const update = {...start, seq:2, delta:true};
  const pack = (...bytes) => Buffer.from(bytes).toString("base64");
  for (const revealedData of ["", "====", "AAA=", "AAA", "!!!!", "AAAR".repeat(65),
    pack(8,0,17), pack(0,8,17), pack(1,0,17,1,0,17), pack(0,1,17,7,0,17),
    ...[0,1,16,26,32,113].map(tag => pack(1,1,tag))]) {
    assert.throws(() => apply({...update,revealedData}), /invalid cell batch/);
  }
  assert.throws(() => apply({...update,revealed:[opened.get(0)]}), /invalid cell batch/);
  assert.throws(() => apply({...update,phase:"ended"}), /invalid cell batch/);
  assert.throws(() => apply({...update,phase:"waiting"}), /invalid cell batch/);
  assert.equal(opened.size, 2);
  apply({...update, revealedData:pack(7,7,105)});
  assert.deepEqual(opened.get(63), {x:7,y:7,value:8,openedBy:"p4"});
}

function checkStates() {
  const viewers = new Map();
  let results = 0, compact = 0;
  let states = 0, deltas = 0, retained = 0, partial = 0, appended = 0, cleared = false, hit = false, switched = false;
  for (const {socket, body} of frames) {
    if (body.type === "welcome") {
      if (viewers.has(socket)) switched = true;
      viewers.set(socket, {apply:createRoomView(), room:body.roomId, seat:body.playerId, chat:[]});
    }
    if (body.type !== "state") continue;
    const viewer = viewers.get(socket);
    assert.ok(viewer && body.state.roomId === viewer.room, "State without matching welcome");
    const state = body.state;
    if (state.revealedData) compact++;
    if (state.delta) {
      deltas++;
      if (deltas === 1) assert.throws(() => createRoomView()(state), /missing board baseline/);
      if (state.phase === "ended") {
        results++;
        assert.throws(() => createRoomView()(state), /missing board baseline/);
        assert.deepEqual(state.revealed, []);
        assert.deepEqual(state.marks, []);
        assert.throws(() => viewer.apply({...state,roster:state.roster+1}), /missing board baseline/);
        assert.throws(() => viewer.apply({...state,marks:[{x:0,y:0,state:"flag"}]}), /missing board baseline/);
      }
    }
    const {opened, marks, players, chat, events} = viewer.apply(state);
    assert.ok(players.some(player => player.id === viewer.seat));
    if (state.partialPlayers) {
      partial++;
      assert.equal(state.phase, "playing");
      assert.throws(() => createRoomView()({...state,delta:false}), /missing player baseline/);
      assert.deepEqual(players.map(p => p.id),viewer.players.map(p => p.id));
      for (const p of players) {
        assert.equal(p, state.players.find(change => change.id === p.id) ?? viewer.players.find(old => old.id === p.id));
      }
    } else assert.equal(players,state.players);
    viewer.players = players;
    assert.ok(Array.isArray(events) && events.length <= 12);
    if (state.keepEvents) {
      retained++;
      assert.equal(events.length, state.keepEvents + state.events.length);
      assert.equal(state.phase, "playing");
    }
    for (const event of events) {
      if (event.type === "hit") assert.equal(event.playerId, viewer.seat, "Private hit retained by peer");
    }
    states++;
    if (state.keepChat) {
      appended++;
      // Isolate chat when the same frame also reuses the final board.
      assert.throws(() => createRoomView()({...state,delta:false}), /missing chat baseline/);
      assert.ok(state.keepChat <= viewer.chat.length && state.chat.length > 0);
      viewer.chat = viewer.chat.slice(-state.keepChat).concat(state.chat);
      assert.ok(viewer.chat.length <= 30);
    } else if (state.chat) {
      if (viewer.chat.length && !state.chat.length) cleared = true;
      viewer.chat = state.chat;
    }
    assert.ok(JSON.stringify(chat) === JSON.stringify(viewer.chat), "Chat reconstruction mismatch");
    let mines = 0;
    for (const [index, cell] of opened) {
      assert.equal(index, cell.y * state.width + cell.x);
      assert.ok(index >= 0 && index < state.width * state.height);
      assert.ok(!marks.has(index), "Opening must remove a mark");
      if (cell.value === -1) {
        mines++;
        if (state.phase === "playing") {
          hit = true;
          assert.equal(cell.openedBy, viewer.seat, "Mine hit shown to another seat");
        }
      }
    }
    assert.equal(opened.size - mines, state.revealedSafe);
    if (state.phase === "ended") assert.equal(mines, state.mineCount);
    for (const {x,y,state:value} of state.marks) {
      assert.equal(marks.get(y * state.width + x), value || undefined);
    }
    assert.equal(viewer.apply(state), undefined, "Duplicate sequence applied twice");
  }
  assert.ok(appended > 0, "Expected a chat append");
  assert.ok(compact >= 2, "Expected compact final boards");
  assert.ok(results >= 2, "Expected both players to reuse their final board");
  assert.ok(deltas > 0 && retained > 0 && partial > 0 && cleared && hit && switched, "Expected deltas, retained events and players, chat reset, hit and room switch");
  console.log(states+" state updates including "+deltas+" deltas applied with the guide");
}

async function checkEvents() {
  const mime = "application/x-ndjson";
  const response = (data, type=mime, status=200) =>
    new Response(data, {status, headers:{"Content-Type":type+"; charset=utf-8"}});
  async function collect(input) {
    const rows = [];
    for await (const item of readEvents(input)) rows.push(item);
    return rows;
  }
  const expected = [...events, {text:"고양이 🐾"}];
  const data = new TextEncoder().encode("\n"+expected.map(row => JSON.stringify(row)).join("\n\n")+"\n");
  const pieces = new ReadableStream({
    start(controller) {
      for (const byte of data) controller.enqueue(Uint8Array.of(byte));
      controller.close();
    }
  });
  for (const body of [data, pieces]) {
    const input = response(body);
    const actual = await collect(input);
    assert.ok(JSON.stringify(actual) === JSON.stringify(expected), "Decoded record mismatch");
    assert.equal(input.body.locked, false);
  }
  assert.deepEqual(await collect(response('{"accessChanged":true}',"application/json")), [{accessChanged:true}]);
  await assert.rejects(collect(response('{"code":"session_changed"}',"application/json",409)), {status:409, code:"session_changed"});
  await assert.rejects(collect(response("forbidden","text/plain",403)), {status:403});
  await assert.rejects(collect(response("ok","text/plain")), /unexpected stream format/);
  await assert.rejects(collect(response("{}")), /incomplete record/);
  await assert.rejects(collect(response("oops\n")), SyntaxError);
  await assert.rejects(collect(response(Uint8Array.of(0xff))), TypeError);
  let cancelled = false;
  const live = new ReadableStream({
    start(controller) { controller.enqueue(data); },
    cancel() { cancelled = true; }
  });
  for await (const item of readEvents(response(live))) {
    assert.ok(item);
    break;
  }
  assert.ok(cancelled && !live.locked, "Reader still active after early exit");
  console.log("Stream decoder passed whole and one-byte chunks, blanks, one-shot JSON, failures and cancellation");
}

checkCompactCells();
checkStates();
const timeout = setTimeout(() => {
  console.error("Stream decoder did not finish");
  process.exit(1);
}, 10000);
checkEvents()
  .catch(err => { console.error(err.message); process.exitCode = 1; })
  .finally(() => clearTimeout(timeout));
