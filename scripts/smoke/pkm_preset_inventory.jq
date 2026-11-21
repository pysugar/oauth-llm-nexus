# Read GET /api/gateway/providers from stdin and the preset file via --slurpfile presets.
def member_status($registry; $group):
  . as $member
  | ($registry[$member.provider] // {}) as $provider
  | ([$provider.model_entries[]? | select(.id == $member.model)][0] // {}) as $entry
  | ($group.test_profile // (if $group.kind == "embedding" then "embeddings"
     elif $group.kind == "rerank" then "rerank"
     else "openai-chat" end)) as $profile
  | $member + {status:
      (if $provider == {} then "provider_missing"
       elif $provider.available != true then "provider_unavailable"
       elif $entry == {} then "model_unlisted"
       elif $entry.status == "retired" then "retired"
       elif $entry.status == "scheduled" then "scheduled"
       elif $entry.kind != $group.kind and (($entry.operations // []) | index($group.kind)) == null then "operation_unavailable"
       elif (($entry.test_profiles // []) | index($profile)) == null then "listed_no_test_profile"
       else "listed" end)};

if (.providers | type) != "array" then error("expected a gateway provider inventory")
elif ($presets | length) != 1 or $presets[0].version != 1 or ($presets[0].groups | type) != "array"
then error("expected one v1 PKM preset catalog")
else
  (INDEX(.providers[]; .id)) as $registry
  | [$presets[0].groups[] as $group
     | {id: $group.id, kind: $group.kind, requires: $group.requires,
        members: [$group.members[] | member_status($registry; $group)]}
       + ($group | {aliases, selection, test_profile} | with_entries(select(.value != null)))
       + (if $group.discovery then
            {discovered: ([$group.discovery.providers[] as $id
              | $registry[$id] | select(.available == true) | .model_entries[]?
              | select(.status != "retired" and .status != "scheduled"
                       and (.kind == $group.kind or ((.operations // []) | index($group.kind)) != null)
                       and ((.test_profiles // []) | index("rerank")) != null
                       and (.id | test("(:|-)cloud$"; "i") | not))
              | {provider: $id, model: .id, status: "needs_local_probe"}] | unique_by([.provider, .model])),
             pool_status: (if ($group.members | length) == 0 then "awaiting_verified_members" else "configured" end)}
          else {} end)]
end
