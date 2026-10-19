<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script>
// Renders CMS copy from its safe tokens (content.js richTokens) as Vue nodes.
// No HTML string is ever inserted, so markup in copy is shown as text.
import {h} from 'vue';
import {richTokens} from '../../content.js';
export default {
  name: 'RichText',
  props: {text: {type: String, default: ''}, tag: {type: String, default: 'p'}},
  setup(props, {attrs}) {
    return () => h(props.tag, attrs, richTokens(props.text).map((t, i) => {
      if (t.t === 'br') return h('br', {key: i});
      if (t.t === 'b') return h('strong', {key: i}, t.text);
      if (t.t === 'i') return h('em', {key: i}, t.text);
      if (t.t === 'a') return h('a', {key: i, href: t.href, target: '_blank', rel: 'noopener noreferrer nofollow'}, t.text);
      return t.text;
    }));
  },
};
</script>
