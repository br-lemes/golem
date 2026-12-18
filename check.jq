def comparable:
  walk(
    if type == "object" then
      del(.description)
      | if has("responses") then .responses |= del(.["451"]) else . end
    else .
    end
  );

.[0] as $sandbox_doc
| .[1] as $standard_doc
| ($standard_doc.paths | comparable) as $standard
| ($sandbox_doc.paths | comparable) as $sandbox
| [
    ($standard | keys[]) as $path
    | select($sandbox | has($path))
    | select($standard[$path] != $sandbox[$path])
    | $path
  ] as $divergent
| if ($divergent | length) > 0 then
    error(
      "common paths differ between standard.json and sandbox.json: "
      + ($divergent | join(", "))
    )
  else
    true
  end
