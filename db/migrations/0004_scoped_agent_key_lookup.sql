DROP FUNCTION IF EXISTS public.eais_lookup_agent_key(text);

CREATE OR REPLACE FUNCTION public.eais_lookup_agent_key(p_key_hash text)
 RETURNS TABLE(id text, tenant_id text, workspace_id text, agent_id text, owner_sub text, name text, scopes jsonb)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public'
AS $function$
BEGIN
  RETURN QUERY
  SELECT k.id, k.tenant_id, COALESCE(k.workspace_id, ''), COALESCE(k.agent_id, ''), k.owner_sub, k.name, k.scopes
  FROM public.eais_agent_keys k
  WHERE k.key_hash = p_key_hash
    AND k.revoked_at IS NULL
  LIMIT 1;
END;
$function$;

REVOKE ALL ON FUNCTION public.eais_lookup_agent_key(p_key_hash text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.eais_lookup_agent_key(p_key_hash text) TO eais_app;
