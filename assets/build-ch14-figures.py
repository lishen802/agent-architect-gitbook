"""第 14 章插图：图 14-1 三类请求的路由；图 14-2 知识问答的受控链路；图 14-3 知识客服的三阶段演进。"""
from figlib import Figure


def routing():
    f = Figure(1000, 820, '图 14-1 三类请求的路由',
               '用户问题先进入按职责路由。知识解释检索适用文档并由系统校验引用，交付带来源的回答或证据不足，不读取订单、不提交变更。'
               '实时查询在核验身份后调用业务接口，交付本人可见的记录，订单不写入文档索引。'
               '业务办理生成结构化草稿，确认后提交并按业务记录核对；提交是独立的受控动作。',
               label='图 14-1｜三类请求的路由：先按交付物分流，再选择控制方式')
    q = f.card(280, 84, 440, '用户：在同一个聊天窗口提问', [], kind='human', h=56)
    rtr = f.card(280, 180, 440, '按职责路由', ['系统校验请求类型，不按聊天轮数选择控制方式'], kind='code', h=80)
    f.arrow((q['cx'], q['b'] + 4), (rtr['cx'], rtr['y'] - 6), style='main', towards=(rtr['cx'], rtr['cy']))

    W, Y = 292, 330
    xs = [36, 354, 672]
    specs = [
        ('知识解释', 'model',
         ['检索适用版本的文档', '系统校验每条引用', '交付带来源的回答', '或说明证据不足'],
         '不读订单、不提交变更'),
        ('实时查询', 'external',
         ['核验登录与资源归属', '调用权威业务接口', '按字段权限筛选结果', '交付本人可见的记录'],
         '订单不写入文档索引'),
        ('业务办理', 'human',
         ['生成结构化草稿', '业务规则校验', '用户确认后提交', '按业务记录核对结果'],
         '提交是独立的受控动作'),
    ]
    tops = []
    for x, (title, kind, lines, foot) in zip(xs, specs):
        f.group(x, Y, W, 370, title, kind='state')
        c = f.card(x + 14, Y + 28, W - 28, '链路', lines, kind=kind, h=210, align='left')
        f.card(x + 14, Y + 254, W - 28, foot, [], kind='risk', h=58, tsize=17)
        tops.append(c)
    # arrows from router to each column
    f.arrow((rtr['cx'], rtr['b'] + 4), (tops[1]['cx'], Y - 6), style='main', towards=(tops[1]['cx'], tops[1]['cy']))
    f.arrow((rtr['x'] + 40, rtr['b'] + 4), (rtr['x'] + 40, rtr['b'] + 28), (tops[0]['cx'], rtr['b'] + 28),
            (tops[0]['cx'], Y - 6), style='main', towards=(tops[0]['cx'], tops[0]['cy']))
    f.arrow((rtr['r'] - 40, rtr['b'] + 4), (rtr['r'] - 40, rtr['b'] + 28), (tops[2]['cx'], rtr['b'] + 28),
            (tops[2]['cx'], Y - 6), style='main', towards=(tops[2]['cx'], tops[2]['cy']))
    f.legend(36, 796, ['human', 'code', 'model', 'external', 'state', 'risk'], extra=[('main', '分流')])
    f.save('14-request-routing.svg')


def pipeline():
    f = Figure(1000, 1060, '图 14-2 知识问答的受控链路',
               '左列是主路径：确认产品与版本；按权限、产品、版本过滤后检索；检查材料是否适用；模型起草带事实标识的回答；'
               '系统校验每条引用都在适用集合中，通过后输出带来源的回答。'
               '右列：文档库为检索提供版本与权限元数据；范围不清时澄清；引用不在适用集合中则拒绝；没有适用依据时说明证据不足，不编造政策。',
               label='图 14-2｜知识问答的受控链路：引用必须指向过滤之后的适用材料')
    LX, LW = 36, 440
    RX, RW = 540, 424
    steps = [
        ('用户提问', [], 'human', 56),
        ('确认产品与版本', ['可从有效订单推断，并在回答中注明'], 'code', 80),
        ('授权范围内检索', ['先过滤权限、产品、版本，再排序'], 'external', 80),
        ('适用性检查', ['去掉错误版本与已废止材料'], 'code', 80),
        ('模型起草回答', ['每条主张带事实标识，只是提议'], 'model', 80),
        ('系统校验引用', ['事实必须在本次适用集合中'], 'code', 80),
        ('带来源的回答', ['附文档标题与版本'], 'state', 80),
    ]
    cards = []
    y = 84
    for title, lines, kind, h in steps:
        c = f.card(LX, y, LW, title, lines, kind=kind, h=h)
        cards.append(c)
        y = c['b'] + 28
    for a, b in zip(cards, cards[1:]):
        f.arrow((a['cx'], a['b'] + 4), (b['cx'], b['y'] - 6), style='main', towards=(b['cx'], b['cy']))

    lib = f.card(RX, cards[2]['y'], RW, '文档库', ['版本、地区、公开或内部', '事实登记在元数据中'], kind='state', h=96)
    f.arrow((lib['x'] - 6, lib['cy']), (cards[2]['r'] + 6, cards[2]['cy']), style='flow', towards=(cards[2]['cx'], cards[2]['cy']))

    exits = [
        (cards[1], '澄清，返回用户', '列出产品或版本，由用户选择', 'human', 'loop'),
        (cards[5], '引用无效', '错误版本、越权或编造的事实', 'risk', 'fail'),
        (cards[5], '证据不足', '不写成确定的政策结论', 'risk', 'fail'),
    ]
    # place two exits at validator, one at scope — need vertical room on the right below lib
    ey = lib['b'] + 28
    # clarify from scope card (cards[1]) to the right, above lib? cards[1] is higher than lib.
    clar = f.card(RX, cards[1]['y'], RW, '澄清，返回用户', ['列出产品或版本，由用户选择'], kind='human', h=80)
    f.arrow((cards[1]['r'] + 6, cards[1]['cy']), (clar['x'] - 8, clar['cy']), style='loop', towards=(clar['cx'], clar['cy']))
    assert abs(clar['cy'] - cards[1]['cy']) < 5 or (clar['y'] <= cards[1]['cy'] <= clar['b'])

    gap = f.card(RX, cards[3]['y'], RW, '证据不足', ['没有适用材料时说明缺口', '不写成确定的政策结论'], kind='risk', h=96)
    f.arrow((cards[3]['r'] + 6, cards[3]['cy']), (gap['x'] - 8, gap['cy']), style='fail', towards=(gap['cx'], gap['cy']))
    inv = f.card(RX, cards[5]['y'], RW, '引用无效', ['错误版本、越权或编造的事实'], kind='risk', h=80)
    f.arrow((cards[5]['r'] + 6, cards[5]['cy']), (inv['x'] - 8, inv['cy']), style='fail', towards=(inv['cx'], inv['cy']))
    assert gap['y'] >= lib['b'] + 8, '证据不足与文档库重叠'
    assert inv['y'] >= cards[4]['b'] + 4, '引用无效与起草卡片错位'

    f.legend(36, 1016, ['human', 'code', 'model', 'external', 'state', 'risk'])
    f.legend(36, 1048, [], extra=[('main', '主路径'), ('flow', '提供语料'), ('loop', '澄清后重来'), ('fail', '拒绝或不足')],
             neutral=False)
    f.save('14-answer-pipeline.svg')


def stages():
    f = Figure(1000, 780, '图 14-3 知识客服的三阶段演进',
               '阶段一是固定检索问答，交付带来源的回答或缺口。阶段二保留阶段一，增加会话状态、澄清与转接规则、可追踪的人工交接。'
               '阶段三保留阶段二，增加按职责路由、业务查询接口、结构化草稿、确认后提交与结果核对。'
               '每一阶段只增加新交付物要求的部件，与对话轮数无关。',
               label='图 14-3｜知识客服的三阶段演进：每一阶段只增加新需求要求的部件')
    W, Y, H = 292, 88, 560
    xs = [36, 354, 672]
    columns = [
        ('阶段一 · 知识问答', '交付：带来源的回答或缺口',
         [('确认适用范围', 'code'), ('授权范围内检索', 'external'),
          ('基于材料生成', 'model'), ('引用与结果检查', 'code')]),
        ('阶段二 · 多轮与转人工', '交付：可追踪的会话与交接',
         [('保留阶段一链路', 'state'), ('会话中的已确认范围', 'state'),
          ('澄清与转接规则', 'code'), ('人工接手与交接包', 'human')]),
        ('阶段三 · 业务办理', '交付：经核对的业务结果',
         [('保留阶段二链路', 'state'), ('按职责路由', 'code'),
          ('权威业务接口', 'external'), ('草稿、确认、提交、核对', 'human')]),
    ]
    for x, (name, sub, items) in zip(xs, columns):
        f.group(x, Y, W, H, name, kind='state')
        f.text(x + 16, Y + 36, sub, 17, '#475569')
        prev = None
        y = Y + 56
        for title, kind in items:
            h = 84
            c = f.card(x + 16, y, W - 32, title, [], kind=kind, h=h, tsize=18)
            if prev:
                f.arrow((c['cx'], prev['b'] + 4), (c['cx'], c['y'] - 6), style='flow', towards=(c['cx'], c['cy']))
            prev = c
            y = c['b'] + 22
    f.text(36, 678, '新增依据是新的交付物，不是把聊天轮数当作采用智能体循环的理由。', 17, '#475569')
    f.legend(36, 716, ['model', 'code', 'external', 'human', 'state'], extra=[('flow', '本阶段顺序')])
    f.save('14-support-stages.svg')


if __name__ == '__main__':
    routing()
    pipeline()
    stages()
