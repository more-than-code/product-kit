// Spike step 5: Tutored mobile's own SSE parser and UI stream reducer over Go streams.
import 'dart:io';
import 'file:///home/user/ttd-mobileapp/lib/core/api/sse.dart';
import 'file:///home/user/ttd-mobileapp/lib/core/api/ui_message_stream.dart';

Future<void> main(List<String> files) async {
  var failed = false;
  for (final f in files) {
    final r = UiMessageStreamReducer();
    var events = 0, ignored = 0, done = false;
    await for (final e in parseSseEvents(File(f).openRead())) {
      events++;
      if (e.isDone) done = true;
      if (r.apply(e) == null) ignored++;
    }
    final parts = r.message.parts.map((p) => switch (p) {
          TextPart t => 'text(${t.text.length} chars)',
          ToolPart t => 'tool-${t.toolName}:${t.state}',
          _ => p.runtimeType.toString(),
        });
    final ok = done && r.message.parts.isNotEmpty;
    if (!ok) failed = true;
    print('${ok ? "ok  " : "FAIL"} ${f.split('/').last}: events=$events ignored=$ignored done=$done parts=${parts.join(",")}');
  }
  exit(failed ? 1 : 0);
}
