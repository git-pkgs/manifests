project('render-demo', 'c',
  version: '1.2.0',
  license: ['MIT', 'BSD-3-Clause'],
)
zlib = dependency('zlib', version: '>=1.2') # dependency('comment')
crypto = dependency('crypto', native: false)
generator = dependency('generator', native: true)
deps = [dependency('thread-lib', native: get_option('native_tools'))]
marker = '''dependency('inside-triple')'''
message('dependency(\'inside-string\')')
dynamic = dependency('prefix-' + get_option('arch'))
indirect = provider.dependency('method')
subdir('unread')
